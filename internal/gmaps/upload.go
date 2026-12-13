package gmaps

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/thedavidweng/beli-cli/internal/export"
)

type Uploader struct {
	Driver    Driver
	Session   string
	Target    BrowserTarget
	ExportDir string

	exportDirOnce sync.Once
	exportDirAbs  string
}

func poll[T any](ctx context.Context, drv Driver, attempts int, interval time.Duration, probe func() (T, bool)) (value T, ok bool, err error) {
	for range attempts {
		if err := drv.Sleep(ctx, interval); err != nil {
			return value, false, err
		}
		if value, ok := probe(); ok {
			return value, true, nil
		}
	}
	return value, false, nil
}

func (u *Uploader) exportRoot() string {
	u.exportDirOnce.Do(func() {
		absOut, err := filepath.Abs(u.ExportDir)
		if err != nil {
			absOut = u.ExportDir
		}
		u.exportDirAbs = absOut
	})
	return u.exportDirAbs
}

func (u *Uploader) EndSession(ctx context.Context) {
	_ = u.Driver.Call(ctx, "end_session", endSessionArgs{Session: u.Session}, nil)
}

func (u *Uploader) UploadPlace(ctx context.Context, place *export.PlaceExport) PlaceResult {
	start := time.Now()
	res := PlaceResult{
		BusinessID: place.BusinessID,
		Name:       place.Name,
		Photos:     len(place.Photos),
	}
	finish := func(status PlaceStatus, detail string) PlaceResult {
		res.Status = status
		res.Detail = detail
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}

	photoDir := filepath.Join(u.exportRoot(), filepath.FromSlash(place.PhotoDir))
	if st, statErr := os.Stat(photoDir); statErr != nil || !st.IsDir() {
		return finish(StatusFailed, fmt.Sprintf("photo folder missing: %s", photoDir))
	}
	folderName := filepath.Base(photoDir)

	u.closeStraySheets(ctx)

	tabOpened := false
	defer func() {
		if tabOpened {
			u.closeActiveMapsTab(ctx)
		}
	}()
	if err := u.Driver.OpenURL(ctx, u.Target.AppName, place.GoogleMapsURL); err != nil {
		return finish(StatusFailed, fmt.Sprintf("open url: %v", err))
	}
	tabOpened = true

	addBtn, overviewTok, loadedLabel, err := u.waitForAddPhotosButton(ctx)
	if err != nil {
		return finish(StatusSkipped, err.Error())
	}

	if addBtn.Frame == nil {
		addBtn, err = u.scrollButtonIntoView(ctx, addBtn, overviewTok)
		if err != nil {
			return finish(StatusFailed, err.Error())
		}
	}

	beforeWins := u.listWindowIDs(ctx)
	if err := u.clickToken(ctx, addBtn.ElementToken); err != nil {
		return finish(StatusFailed, fmt.Sprintf("click Add photos: %v", err))
	}

	openWid := u.waitForOpenDialog(ctx, beforeWins)
	if openWid == 0 {
		return finish(StatusFailed, "Open file dialog did not appear")
	}

	if err := u.selectFolderPhotos(ctx, openWid, photoDir, folderName, place.BusinessID); err != nil {
		u.closeStraySheets(ctx)
		return finish(StatusFailed, err.Error())
	}

	postTok, err := u.waitForPostReady(ctx, len(place.Photos))
	if err != nil {
		return finish(StatusFailed, err.Error())
	}

	if err := u.clickToken(ctx, postTok); err != nil {
		return finish(StatusFailed, fmt.Sprintf("click Post: %v", err))
	}

	doneTok, err := u.waitForConfirmation(ctx)
	if err != nil {
		return finish(StatusFailed, err.Error())
	}
	if doneTok != "" {
		_ = u.clickToken(ctx, doneTok)
		_ = u.Driver.Sleep(ctx, 250*time.Millisecond)
	}
	return finish(StatusUploaded, loadedLabel)
}

type addPhotosState struct {
	button      *axElement
	overviewTok string
	label       string
}

func (u *Uploader) waitForAddPhotosButton(ctx context.Context) (addBtn *axElement, overviewTok, lastLabel string, err error) {
	state := addPhotosState{}
	probe := func() (addPhotosState, bool) {
		ws, probeErr := u.windowState(ctx, u.Target.WindowID, "Add photos & videos|Overview of|See photos")
		if probeErr != nil {
			return state, false
		}
		var webLabel string
		state.button = nil
		for i := range ws.Elements {
			e := &ws.Elements[i]
			switch {
			case e.Role == "AXWebArea":
				webLabel = e.Label
			case e.Role == "AXButton" && e.Label == "Add photos & videos":
				state.button = e
			case e.Role == "AXRadioButton" && strings.HasPrefix(e.Label, "Overview of "):
				state.overviewTok = e.ElementToken
			}
		}
		if webLabel != "" {
			state.label = webLabel
		}
		return state, state.button != nil && strings.HasSuffix(webLabel, "- Google Maps")
	}
	state, ok, err := poll(ctx, u.Driver, 18, 600*time.Millisecond, probe)
	if err != nil {
		return nil, "", "", err
	}
	if !ok {
		return nil, "", state.label, fmt.Errorf("add photos & videos button not found (page=%q)", state.label)
	}
	return state.button, state.overviewTok, state.label, nil
}

type scrollState struct {
	button      *axElement
	overviewTok string
}

func (u *Uploader) scrollButtonIntoView(ctx context.Context, addBtn *axElement, overviewTok string) (*axElement, error) {
	state := scrollState{button: addBtn, overviewTok: overviewTok}
	probe := func() (scrollState, bool) {
		tok := state.overviewTok
		if tok == "" && state.button != nil {
			tok = state.button.ElementToken
		}
		_ = u.Driver.Call(ctx, "scroll", scrollArgs{
			ElementToken: tok,
			Direction:    "down",
			Amount:       18,
			By:           "line",
			Session:      u.Session,
		}, nil)
		ws, probeErr := u.windowState(ctx, u.Target.WindowID, "Add photos & videos|Overview of")
		if probeErr != nil {
			return state, false
		}
		for i := range ws.Elements {
			e := &ws.Elements[i]
			if e.Role == "AXButton" && e.Label == "Add photos & videos" {
				state.button = e
			}
			if e.Role == "AXRadioButton" && strings.HasPrefix(e.Label, "Overview of ") {
				state.overviewTok = e.ElementToken
			}
		}
		return state, state.button != nil && state.button.Frame != nil
	}
	state, _, err := poll(ctx, u.Driver, 5, 300*time.Millisecond, probe)
	if err != nil {
		return nil, err
	}
	if state.button == nil {
		return nil, errors.New("add photos button disappeared after scrolling")
	}
	return state.button, nil
}

func (u *Uploader) waitForOpenDialog(ctx context.Context, before map[int]bool) int {
	probe := func() (int, bool) {
		wins := u.listAppWindows(ctx)
		for _, w := range wins {
			if w.IsOnScreen && w.Title == "Open" && !before[w.WindowID] {
				return w.WindowID, true
			}
		}
		for _, w := range wins {
			if w.IsOnScreen && w.Title == "Open" {
				return w.WindowID, true
			}
		}
		return 0, false
	}
	wid, ok, err := poll(ctx, u.Driver, 12, 350*time.Millisecond, probe)
	if err != nil || !ok {
		return 0
	}
	return wid
}

func (u *Uploader) selectFolderPhotos(ctx context.Context, openWid int, photoDir, folderName string, businessID int) error {
	beforeGo := u.listWindowIDs(ctx)
	if err := u.hotkey(ctx, openWid, []string{"cmd", "shift", "g"}); err != nil {
		return fmt.Errorf("open Go-to-Folder sheet: %w", err)
	}

	goToWid, ok, err := poll(ctx, u.Driver, 10, 250*time.Millisecond, func() (int, bool) {
		for _, w := range u.listAppWindows(ctx) {
			if w.IsOnScreen && !beforeGo[w.WindowID] {
				return w.WindowID, true
			}
		}
		return 0, false
	})
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("go-to-folder sheet did not appear")
	}

	if err := u.Driver.CopyClipboard(ctx, photoDir); err != nil {
		return fmt.Errorf("copy folder path: %w", err)
	}
	if err := u.hotkey(ctx, goToWid, []string{"cmd", "a"}); err != nil {
		return err
	}
	if err := u.hotkey(ctx, goToWid, []string{"cmd", "v"}); err != nil {
		return err
	}
	if err := u.Driver.Sleep(ctx, 350*time.Millisecond); err != nil {
		return err
	}
	if err := u.pressKey(ctx, goToWid, "Return"); err != nil {
		return err
	}
	if err := u.Driver.Sleep(ctx, 600*time.Millisecond); err != nil {
		return err
	}

	wsOpen, err := u.windowState(ctx, openWid, "Where:|OKButton|jpg")
	if err != nil {
		return fmt.Errorf("read Open dialog: %w", err)
	}
	var whereVal string
	for _, e := range wsOpen.Elements {
		if e.Role == "AXPopUpButton" && e.Label == "Where:" {
			whereVal = e.Value
			break
		}
	}
	if !folderMatches(whereVal, folderName, businessID) {
		return fmt.Errorf("folder mismatch: expected %q, got %q", folderName, whereVal)
	}

	if err := u.hotkey(ctx, openWid, []string{"cmd", "a"}); err != nil {
		return err
	}
	if err := u.Driver.Sleep(ctx, 250*time.Millisecond); err != nil {
		return err
	}

	wsSel, err := u.windowState(ctx, openWid, "OKButton")
	if err != nil {
		return fmt.Errorf("read Open button: %w", err)
	}
	for _, e := range wsSel.Elements {
		if e.Role == "AXButton" && e.Label == "Open" && e.Enabled != nil && *e.Enabled {
			return u.clickToken(ctx, e.ElementToken)
		}
	}
	return errors.New("open button stayed disabled after selecting all files")
}

func (u *Uploader) waitForPostReady(ctx context.Context, expectedPhotos int) (string, error) {
	probe := func() (string, bool) {
		ws, probeErr := u.windowState(ctx, u.Target.WindowID, "Post Editor dialog|Post|Remove media")
		if probeErr != nil {
			return "", false
		}
		var postTok string
		rmCount := 0
		for _, e := range ws.Elements {
			if e.Role == "AXButton" && e.Label == "Remove media" {
				rmCount++
			}
			if e.Role == "AXButton" && e.Label == "Post" && (e.Enabled == nil || *e.Enabled) {
				postTok = e.ElementToken
			}
		}
		return postTok, postTok != "" && rmCount >= expectedPhotos
	}
	postTok, ok, err := poll(ctx, u.Driver, 35, 600*time.Millisecond, probe)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("post button did not become ready for %d photo(s)", expectedPhotos)
	}
	return postTok, nil
}

func (u *Uploader) waitForConfirmation(ctx context.Context) (string, error) {
	probe := func() (string, bool) {
		ws, probeErr := u.windowState(ctx, u.Target.WindowID, "earned points|See your posts|Done|Thank")
		if probeErr != nil {
			return "", false
		}
		var confirmed bool
		var doneTok string
		for _, e := range ws.Elements {
			if strings.Contains(e.Label, "See your posts") || strings.Contains(e.Value, "earned points") {
				confirmed = true
			}
			if e.Role == "AXButton" && e.Label == "Done" {
				confirmed = true
				doneTok = e.ElementToken
			}
		}
		return doneTok, confirmed
	}
	doneTok, ok, err := poll(ctx, u.Driver, 35, 600*time.Millisecond, probe)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New("upload confirmation dialog did not appear")
	}
	return doneTok, nil
}

func (u *Uploader) closeStraySheets(ctx context.Context) {
	for range 4 {
		wins := u.listAppWindows(ctx)
		dismissed := false
		for _, w := range wins {
			if !w.IsOnScreen {
				continue
			}
			if w.Title == "" {
				if ws, err := u.windowState(ctx, w.WindowID, "CloseButton|Cancel"); err == nil {
					for _, e := range ws.Elements {
						if e.Role == "AXButton" {
							_ = u.clickToken(ctx, e.ElementToken)
							dismissed = true
							break
						}
					}
				}
				break
			}
			if w.Title == "Open" {
				if ws, err := u.windowState(ctx, w.WindowID, "CancelButton"); err == nil {
					for _, e := range ws.Elements {
						if e.Role == "AXButton" && e.Label == "Cancel" {
							_ = u.clickToken(ctx, e.ElementToken)
							dismissed = true
							break
						}
					}
				}
				break
			}
		}
		if !dismissed {
			return
		}
		_ = u.Driver.Sleep(ctx, 400*time.Millisecond)
	}
}

func (u *Uploader) closeActiveMapsTab(ctx context.Context) {
	ws, err := u.windowState(ctx, u.Target.WindowID, "Google Maps")
	if err != nil {
		return
	}
	for _, e := range ws.Elements {
		if e.Role == "AXWebArea" && (e.Label == "Google Maps" || strings.HasSuffix(e.Label, "- Google Maps")) {
			_ = u.hotkey(ctx, u.Target.WindowID, []string{"cmd", "w"})
			_ = u.Driver.Sleep(ctx, 300*time.Millisecond)
			return
		}
	}
}
