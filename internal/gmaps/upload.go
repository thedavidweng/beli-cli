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

	exportDirOnce   sync.Once
	exportDirAbs    string
	straySheetsOnce sync.Once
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

	steps := defaultUploadSteps
	plan := planUploadPlace(u.exportRoot(), place)
	if st, statErr := os.Stat(plan.photoDir); statErr != nil || !st.IsDir() {
		return finish(StatusFailed, fmt.Sprintf("photo folder missing: %s", plan.photoDir))
	}

	u.closeStraySheetsOnce(ctx)

	tabOpened := false
	tabVerified := false
	defer func() {
		if tabOpened {
			u.closeActiveMapsTab(ctx, tabVerified)
		}
	}()
	if err := u.Driver.OpenURL(ctx, u.Target.AppName, place.GoogleMapsURL); err != nil {
		return finish(StatusFailed, fmt.Sprintf("open url: %v", err))
	}
	tabOpened = true

	addBtn, overviewTok, loadedLabel, err := u.waitForAddPhotosButton(ctx, steps.addPhotos)
	if err != nil {
		return finish(StatusSkipped, err.Error())
	}

	if addBtn.Frame == nil {
		addBtn, err = u.scrollButtonIntoView(ctx, addBtn, overviewTok, steps.scrollButton)
		if err != nil {
			return finish(StatusFailed, err.Error())
		}
	}

	if err := u.clickToken(ctx, addBtn.ElementToken); err != nil {
		return finish(StatusFailed, fmt.Sprintf("click Add photos: %v", err))
	}

	dialog, err := u.openFileDialog(ctx, steps.fileDialog)
	if err != nil {
		return finish(StatusFailed, err.Error())
	}

	if err := u.selectFolderPhotos(ctx, dialog, &plan, steps.folderSelect); err != nil {
		u.closeStraySheets(ctx)
		return finish(StatusFailed, err.Error())
	}

	postTok, err := u.waitForPostReady(ctx, plan.expectedPhotos, steps.postReady)
	if err != nil {
		return finish(StatusFailed, err.Error())
	}

	if err := u.clickToken(ctx, postTok); err != nil {
		return finish(StatusFailed, fmt.Sprintf("click Post: %v", err))
	}

	if err := u.waitForConfirmation(ctx, steps.confirmation); err != nil {
		return finish(StatusFailed, err.Error())
	}
	tabVerified = true
	return finish(StatusUploaded, loadedLabel)
}

type addPhotosState struct {
	button      *axElement
	overviewTok string
	label       string
}

func (u *Uploader) waitForAddPhotosButton(ctx context.Context, stage uploadStagePlan) (addBtn *axElement, overviewTok, lastLabel string, err error) {
	state := addPhotosState{}
	probe := func(ctx context.Context) (addPhotosState, bool) {
		ws, probeErr := u.windowState(ctx, u.Target.WindowID, stage.query)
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
	state, ok, err := pollAdaptive(ctx, u.Driver, pollTiming{timeout: stage.timeout, maxAttempts: stage.maxAttempts}, probe)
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

func (u *Uploader) scrollButtonIntoView(ctx context.Context, addBtn *axElement, overviewTok string, stage uploadStagePlan) (*axElement, error) {
	state := scrollState{button: addBtn, overviewTok: overviewTok}
	probe := func(ctx context.Context) (scrollState, bool) {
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
		ws, probeErr := u.windowState(ctx, u.Target.WindowID, stage.query)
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
	state, ok, err := pollAdaptive(ctx, u.Driver, pollTiming{timeout: stage.timeout, maxAttempts: stage.maxAttempts}, probe)
	if err != nil {
		return nil, err
	}
	if state.button == nil {
		return nil, errors.New("add photos button disappeared after scrolling")
	}
	if !ok || state.button.Frame == nil {
		return nil, errors.New("add photos button did not become visible after scrolling")
	}
	return state.button, nil
}

type fileDialogState struct {
	openWid int
	goToWid int
}

func scanFileDialogWindows(wins []BrowserWindow) fileDialogState {
	state := fileDialogState{}
	for _, w := range wins {
		if !w.IsOnScreen {
			continue
		}
		if w.Title == "Open" && state.openWid == 0 {
			state.openWid = w.WindowID
		}
		if w.Title == "" && state.goToWid == 0 {
			state.goToWid = w.WindowID
		}
	}
	return state
}

func (u *Uploader) openFileDialog(ctx context.Context, stage uploadStagePlan) (fileDialogState, error) {
	state := fileDialogState{}
	keys := keysGoToFolder
	sentHotkey := false
	probe := func(ctx context.Context) (fileDialogState, bool) {
		state = scanFileDialogWindows(u.listAppWindows(ctx))
		if state.openWid != 0 && state.goToWid != 0 {
			return state, true
		}
		if state.openWid != 0 && !sentHotkey {
			if err := u.hotkey(ctx, state.openWid, keys); err == nil {
				sentHotkey = true
				state = scanFileDialogWindows(u.listAppWindows(ctx))
				if state.openWid != 0 && state.goToWid != 0 {
					return state, true
				}
			}
		}
		return state, false
	}
	state, ok, err := pollAdaptive(ctx, u.Driver, pollTiming{timeout: stage.timeout, maxAttempts: stage.maxAttempts}, probe)
	if err != nil {
		return state, err
	}
	if !ok {
		return state, errors.New("go-to-folder sheet did not appear")
	}
	return state, nil
}

type folderSelectState struct {
	whereVal string
	openTok  string
}

func (u *Uploader) selectFolderPhotos(ctx context.Context, dialog fileDialogState, plan *uploadPlacePlan, stage uploadStagePlan) error {
	if err := u.Driver.CopyClipboard(ctx, plan.photoDir); err != nil {
		return fmt.Errorf("copy folder path: %w", err)
	}
	if err := u.hotkey(ctx, dialog.goToWid, keysPaste); err != nil {
		return err
	}
	if err := u.pressKey(ctx, dialog.goToWid, "Return"); err != nil {
		return err
	}
	if err := u.hotkey(ctx, dialog.openWid, keysSelectAll); err != nil {
		return err
	}

	state := folderSelectState{}
	probe := func(ctx context.Context) (folderSelectState, bool) {
		ws, probeErr := u.windowState(ctx, dialog.openWid, stage.query)
		if probeErr != nil {
			return state, false
		}
		state.openTok = ""
		for i := range ws.Elements {
			e := &ws.Elements[i]
			if e.Role == "AXPopUpButton" && e.Label == "Where:" {
				state.whereVal = e.Value
			}
			if e.Role == "AXButton" && e.Label == "Open" && e.Enabled != nil && *e.Enabled {
				state.openTok = e.ElementToken
			}
		}
		if folderMatchesCached(state.whereVal, plan.folderName, plan.idSuffix, plan.businessID) && state.openTok == "" {
			_ = u.hotkey(ctx, dialog.openWid, keysSelectAll)
		}
		return state, folderMatchesCached(state.whereVal, plan.folderName, plan.idSuffix, plan.businessID) && state.openTok != ""
	}
	state, ok, err := pollAdaptive(ctx, u.Driver, pollTiming{timeout: stage.timeout, maxAttempts: stage.maxAttempts}, probe)
	if err != nil {
		return err
	}
	if !ok {
		if state.whereVal != "" && !folderMatchesCached(state.whereVal, plan.folderName, plan.idSuffix, plan.businessID) {
			return fmt.Errorf("folder mismatch: expected %q, got %q", plan.folderName, state.whereVal)
		}
		return errors.New("open button stayed disabled after selecting all files")
	}
	return u.clickToken(ctx, state.openTok)
}

func (u *Uploader) waitForPostReady(ctx context.Context, expectedPhotos int, stage uploadStagePlan) (string, error) {
	probe := func(ctx context.Context) (string, bool) {
		ws, probeErr := u.windowState(ctx, u.Target.WindowID, stage.query)
		if probeErr != nil {
			return "", false
		}
		var postTok string
		rmCount := 0
		for i := range ws.Elements {
			e := &ws.Elements[i]
			if e.Role == "AXButton" && e.Label == "Remove media" {
				rmCount++
			}
			if e.Role == "AXButton" && e.Label == "Post" && (e.Enabled == nil || *e.Enabled) {
				postTok = e.ElementToken
			}
		}
		return postTok, postTok != "" && rmCount >= expectedPhotos
	}
	postTok, ok, err := pollAdaptive(ctx, u.Driver, pollTiming{timeout: stage.timeout, maxAttempts: stage.maxAttempts}, probe)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("post button did not become ready for %d photo(s)", expectedPhotos)
	}
	return postTok, nil
}

func (u *Uploader) waitForConfirmation(ctx context.Context, stage uploadStagePlan) error {
	probe := func(ctx context.Context) (bool, bool) {
		ws, probeErr := u.windowState(ctx, u.Target.WindowID, stage.query)
		if probeErr != nil {
			return false, false
		}
		for i := range ws.Elements {
			e := &ws.Elements[i]
			if strings.Contains(e.Label, "See your posts") || strings.Contains(e.Value, "earned points") || e.Label == "Done" {
				return true, true
			}
		}
		return false, false
	}
	_, ok, err := pollAdaptive(ctx, u.Driver, pollTiming{timeout: stage.timeout, maxAttempts: stage.maxAttempts}, probe)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("upload confirmation dialog did not appear")
	}
	return nil
}

func (u *Uploader) closeStraySheetsOnce(ctx context.Context) {
	u.straySheetsOnce.Do(func() {
		u.closeStraySheets(ctx)
	})
}

func (u *Uploader) closeStraySheets(ctx context.Context) {
	stage := defaultUploadSteps.windowClose
	for range 4 {
		wins := u.listAppWindows(ctx)
		targetWid := 0
		query := ""
		for _, w := range wins {
			if !w.IsOnScreen {
				continue
			}
			if w.Title == "" {
				targetWid = w.WindowID
				query = "CloseButton|Cancel"
				break
			}
			if w.Title == "Open" {
				targetWid = w.WindowID
				query = "CancelButton"
				break
			}
		}
		if targetWid == 0 {
			return
		}
		if ws, err := u.windowState(ctx, targetWid, query); err == nil {
			for i := range ws.Elements {
				e := &ws.Elements[i]
				if e.Role == "AXButton" {
					_ = u.clickToken(ctx, e.ElementToken)
					break
				}
			}
		}
		probe := func(ctx context.Context) (bool, bool) {
			for _, w := range u.listAppWindows(ctx) {
				if w.WindowID == targetWid && w.IsOnScreen {
					return false, false
				}
			}
			return true, true
		}
		_, _, _ = pollAdaptive(ctx, u.Driver, pollTiming{timeout: stage.timeout, maxAttempts: stage.maxAttempts}, probe)
	}
}

func (u *Uploader) closeActiveMapsTab(ctx context.Context, verified bool) {
	if !verified {
		ws, err := u.windowState(ctx, u.Target.WindowID, "Google Maps")
		if err != nil {
			return
		}
		found := false
		for i := range ws.Elements {
			e := &ws.Elements[i]
			if e.Role == "AXWebArea" && (e.Label == "Google Maps" || strings.HasSuffix(e.Label, "- Google Maps")) {
				found = true
				break
			}
		}
		if !found {
			return
		}
	}
	_ = u.hotkey(ctx, u.Target.WindowID, keysCloseTab)
}
