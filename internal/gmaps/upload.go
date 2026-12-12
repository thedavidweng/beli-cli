package gmaps

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/thedavidweng/beli-cli/internal/export"
)

var DefaultBrowsers = []string{
	"Dia",
	"Google Chrome",
	"Arc",
	"Brave Browser",
	"Microsoft Edge",
	"Chromium",
	"Safari",
}

type PlaceStatus string

const (
	StatusUploaded PlaceStatus = "uploaded"
	StatusSkipped  PlaceStatus = "skipped"
	StatusFailed   PlaceStatus = "failed"
)

type QueueOptions struct {
	PhotosOnly bool
	Category   string
	BusinessID int
	Limit      int
}

type BrowserWindow struct {
	PID        int    `json:"pid"`
	WindowID   int    `json:"window_id"`
	AppName    string `json:"app_name"`
	Title      string `json:"title"`
	IsOnScreen bool   `json:"is_on_screen"`
	Bounds     struct {
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
	} `json:"bounds"`
}

type BrowserTarget struct {
	AppName  string `json:"app_name"`
	PID      int    `json:"pid"`
	WindowID int    `json:"window_id"`
	Title    string `json:"title"`
}

type PlaceResult struct {
	BusinessID int         `json:"business_id"`
	Name       string      `json:"name"`
	Photos     int         `json:"photos"`
	Status     PlaceStatus `json:"status"`
	Detail     string      `json:"detail"`
	DurationMs int64       `json:"duration_ms"`
}

type UploadSummary struct {
	Browser  BrowserTarget `json:"browser"`
	Queued   int           `json:"queued"`
	Uploaded int           `json:"uploaded"`
	Skipped  int           `json:"skipped"`
	Failed   int           `json:"failed"`
	Photos   int           `json:"photos_uploaded"`
	Results  []PlaceResult `json:"results"`
}

type Driver interface {
	Call(ctx context.Context, tool string, args, out any) error
	OpenURL(ctx context.Context, appName, rawURL string) error
	CopyClipboard(ctx context.Context, text string) error
	Sleep(ctx context.Context, d time.Duration) error
}

type CUADriver struct {
	Binary string
}

func NewCUADriver() (*CUADriver, error) {
	if runtime.GOOS != "darwin" {
		return nil, fmt.Errorf("experimental photo upload currently requires macOS (detected %s)", runtime.GOOS)
	}
	bin, err := exec.LookPath("cua-driver")
	if err != nil {
		return nil, errors.New("cua-driver not found on PATH; install cua-driver and grant macOS Accessibility permission first")
	}
	return &CUADriver{Binary: bin}, nil
}

func (c *CUADriver) Call(ctx context.Context, tool string, args, out any) error {
	rawArgs, err := json.Marshal(args)
	if err != nil {
		return fmt.Errorf("marshal %s args: %w", tool, err)
	}
	cmd := exec.CommandContext(ctx, c.Binary, "call", tool, string(rawArgs))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			return fmt.Errorf("cua-driver %s: %w", tool, err)
		}
		return fmt.Errorf("cua-driver %s: %s", tool, msg)
	}
	if out == nil {
		return nil
	}
	data := bytes.TrimSpace(stdout.Bytes())
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode %s response: %w", tool, err)
	}
	return nil
}

func (c *CUADriver) OpenURL(ctx context.Context, appName, rawURL string) error {
	return exec.CommandContext(ctx, "open", "-a", appName, rawURL).Run()
}

func (c *CUADriver) CopyClipboard(ctx context.Context, text string) error {
	cmd := exec.CommandContext(ctx, "pbcopy")
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func (c *CUADriver) Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func FilterQueue(ds *export.Dataset, done map[int]bool, opts QueueOptions) []export.PlaceExport {
	queue := make([]export.PlaceExport, 0, len(ds.Places))
	for i := range ds.Places {
		p := ds.Places[i]
		if opts.BusinessID > 0 && p.BusinessID != opts.BusinessID {
			continue
		}
		if opts.BusinessID == 0 && done[p.BusinessID] {
			continue
		}
		if len(p.Photos) == 0 || strings.TrimSpace(p.PhotoDir) == "" {
			continue
		}
		if opts.PhotosOnly && strings.TrimSpace(p.Notes) != "" {
			continue
		}
		if opts.Category != "" && !strings.EqualFold(p.Category, opts.Category) {
			continue
		}
		queue = append(queue, p)
		if opts.Limit > 0 && len(queue) >= opts.Limit {
			break
		}
	}
	return queue
}

type listWindowsResp struct {
	Windows []BrowserWindow `json:"windows"`
}

type axElement struct {
	Role         string   `json:"role"`
	Label        string   `json:"label"`
	Value        string   `json:"value"`
	Enabled      *bool    `json:"enabled"`
	ElementToken string   `json:"element_token"`
	Frame        *axFrame `json:"frame"`
}

type axFrame struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

type windowStateResp struct {
	Elements []axElement `json:"elements"`
}

func DetectBrowser(ctx context.Context, drv Driver, session, preferred string) (*BrowserTarget, error) {
	args := map[string]any{"session": session}
	if strings.TrimSpace(preferred) != "" {
		args["app"] = strings.TrimSpace(preferred)
	}
	var resp listWindowsResp
	if err := drv.Call(ctx, "list_windows", args, &resp); err != nil {
		return nil, err
	}

	candidates := DefaultBrowsers
	if strings.TrimSpace(preferred) != "" {
		candidates = []string{strings.TrimSpace(preferred)}
	}

	var best *BrowserWindow
	bestArea := -1.0
	for _, want := range candidates {
		for i := range resp.Windows {
			w := &resp.Windows[i]
			if !strings.EqualFold(w.AppName, want) || w.PID == 0 || w.WindowID == 0 {
				continue
			}
			if isUtilityWindowTitle(w.Title) {
				continue
			}
			area := w.Bounds.Width * w.Bounds.Height
			if w.IsOnScreen {
				area += 1e9
			}
			if area > bestArea {
				best = w
				bestArea = area
			}
		}
		if best != nil {
			break
		}
	}
	if best == nil {
		if preferred != "" {
			return nil, fmt.Errorf("no open browser window found for %q; open it and sign in to Google Maps first", preferred)
		}
		return nil, fmt.Errorf("no running supported browser window found (%s); open your browser signed in to Google Maps or pass --browser", strings.Join(DefaultBrowsers, ", "))
	}
	return &BrowserTarget{
		AppName:  best.AppName,
		PID:      best.PID,
		WindowID: best.WindowID,
		Title:    best.Title,
	}, nil
}

func isUtilityWindowTitle(title string) bool {
	t := strings.TrimSpace(title)
	if t == "" {
		return true
	}
	lower := strings.ToLower(t)
	return lower == "open" || lower == "save panel accessory view" || lower == "bitwarden"
}

type Uploader struct {
	Driver    Driver
	Session   string
	Target    BrowserTarget
	ExportDir string
}

func (u *Uploader) EndSession(ctx context.Context) {
	_ = u.Driver.Call(ctx, "end_session", map[string]any{"session": u.Session}, nil)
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

	absOut, err := filepath.Abs(u.ExportDir)
	if err != nil {
		absOut = u.ExportDir
	}
	photoDir := filepath.Join(absOut, filepath.FromSlash(place.PhotoDir))
	if st, statErr := os.Stat(photoDir); statErr != nil || !st.IsDir() {
		return finish(StatusFailed, fmt.Sprintf("photo folder missing: %s", photoDir))
	}
	folderName := filepath.Base(photoDir)

	u.closeStraySheets(ctx)

	if err := u.Driver.OpenURL(ctx, u.Target.AppName, place.GoogleMapsURL); err != nil {
		return finish(StatusFailed, fmt.Sprintf("open url: %v", err))
	}

	addBtn, overviewTok, loadedLabel, err := u.waitForAddPhotosButton(ctx)
	if err != nil {
		u.closeActiveMapsTab(ctx)
		return finish(StatusSkipped, err.Error())
	}

	if addBtn.Frame == nil {
		addBtn, err = u.scrollButtonIntoView(ctx, addBtn, overviewTok)
		if err != nil {
			u.closeActiveMapsTab(ctx)
			return finish(StatusFailed, err.Error())
		}
	}

	beforeWins := u.listWindowIDs(ctx)
	if err := u.clickToken(ctx, addBtn.ElementToken); err != nil {
		u.closeActiveMapsTab(ctx)
		return finish(StatusFailed, fmt.Sprintf("click Add photos: %v", err))
	}

	openWid := u.waitForOpenDialog(ctx, beforeWins)
	if openWid == 0 {
		u.closeActiveMapsTab(ctx)
		return finish(StatusFailed, "Open file dialog did not appear")
	}

	if err := u.selectFolderPhotos(ctx, openWid, photoDir, folderName, place.BusinessID); err != nil {
		u.closeStraySheets(ctx)
		u.closeActiveMapsTab(ctx)
		return finish(StatusFailed, err.Error())
	}

	postTok, err := u.waitForPostReady(ctx, len(place.Photos))
	if err != nil {
		u.closeActiveMapsTab(ctx)
		return finish(StatusFailed, err.Error())
	}

	if err := u.clickToken(ctx, postTok); err != nil {
		u.closeActiveMapsTab(ctx)
		return finish(StatusFailed, fmt.Sprintf("click Post: %v", err))
	}

	doneTok, err := u.waitForConfirmation(ctx)
	if err != nil {
		u.closeActiveMapsTab(ctx)
		return finish(StatusFailed, err.Error())
	}
	if doneTok != "" {
		_ = u.clickToken(ctx, doneTok)
		_ = u.Driver.Sleep(ctx, 250*time.Millisecond)
	}
	u.closeActiveMapsTab(ctx)
	return finish(StatusUploaded, loadedLabel)
}

func (u *Uploader) waitForAddPhotosButton(ctx context.Context) (addBtn *axElement, overviewTok, lastLabel string, err error) {
	for range 18 {
		if err := u.Driver.Sleep(ctx, 600*time.Millisecond); err != nil {
			return nil, "", "", err
		}
		ws, err := u.windowState(ctx, u.Target.WindowID, "Add photos & videos|Overview of|See photos")
		if err != nil {
			continue
		}
		var webLabel string
		addBtn = nil
		for i := range ws.Elements {
			e := &ws.Elements[i]
			switch {
			case e.Role == "AXWebArea":
				webLabel = e.Label
			case e.Role == "AXButton" && e.Label == "Add photos & videos":
				addBtn = e
			case e.Role == "AXRadioButton" && strings.HasPrefix(e.Label, "Overview of "):
				overviewTok = e.ElementToken
			}
		}
		if webLabel != "" {
			lastLabel = webLabel
		}
		if addBtn != nil && strings.HasSuffix(webLabel, "- Google Maps") {
			return addBtn, overviewTok, webLabel, nil
		}
	}
	return nil, "", lastLabel, fmt.Errorf("add photos & videos button not found (page=%q)", lastLabel)
}

func (u *Uploader) scrollButtonIntoView(ctx context.Context, addBtn *axElement, overviewTok string) (*axElement, error) {
	for range 5 {
		tok := overviewTok
		if tok == "" {
			tok = addBtn.ElementToken
		}
		_ = u.Driver.Call(ctx, "scroll", map[string]any{
			"element_token": tok,
			"direction":     "down",
			"amount":        18,
			"by":            "line",
			"session":       u.Session,
		}, nil)
		if err := u.Driver.Sleep(ctx, 300*time.Millisecond); err != nil {
			return nil, err
		}
		ws, err := u.windowState(ctx, u.Target.WindowID, "Add photos & videos|Overview of")
		if err != nil {
			continue
		}
		for i := range ws.Elements {
			e := &ws.Elements[i]
			if e.Role == "AXButton" && e.Label == "Add photos & videos" {
				addBtn = e
			}
			if e.Role == "AXRadioButton" && strings.HasPrefix(e.Label, "Overview of ") {
				overviewTok = e.ElementToken
			}
		}
		if addBtn != nil && addBtn.Frame != nil {
			return addBtn, nil
		}
	}
	if addBtn == nil {
		return nil, errors.New("add photos button disappeared after scrolling")
	}
	return addBtn, nil
}

func (u *Uploader) waitForOpenDialog(ctx context.Context, before map[int]bool) int {
	for range 12 {
		if err := u.Driver.Sleep(ctx, 350*time.Millisecond); err != nil {
			return 0
		}
		wins := u.listAppWindows(ctx)
		for _, w := range wins {
			if w.IsOnScreen && w.Title == "Open" && !before[w.WindowID] {
				return w.WindowID
			}
		}
		for _, w := range wins {
			if w.IsOnScreen && w.Title == "Open" {
				return w.WindowID
			}
		}
	}
	return 0
}

func (u *Uploader) selectFolderPhotos(ctx context.Context, openWid int, photoDir, folderName string, businessID int) error {
	beforeGo := u.listWindowIDs(ctx)
	if err := u.hotkey(ctx, openWid, []string{"cmd", "shift", "g"}); err != nil {
		return fmt.Errorf("open Go-to-Folder sheet: %w", err)
	}

	var goToWid int
	for range 10 {
		if err := u.Driver.Sleep(ctx, 250*time.Millisecond); err != nil {
			return err
		}
		for _, w := range u.listAppWindows(ctx) {
			if w.IsOnScreen && !beforeGo[w.WindowID] {
				goToWid = w.WindowID
				break
			}
		}
		if goToWid != 0 {
			break
		}
	}
	if goToWid == 0 {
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

// folderMatches accepts either exact equality or matching unique -<business_id> suffix to tolerate macOS APFS NFD/NFC normalization.
func folderMatches(got, want string, businessID int) bool {
	if got == want {
		return true
	}
	suffix := "-" + strconv.Itoa(businessID)
	return businessID > 0 && strings.HasSuffix(got, suffix) && strings.HasSuffix(want, suffix)
}

func (u *Uploader) waitForPostReady(ctx context.Context, expectedPhotos int) (string, error) {
	for range 35 {
		if err := u.Driver.Sleep(ctx, 600*time.Millisecond); err != nil {
			return "", err
		}
		ws, err := u.windowState(ctx, u.Target.WindowID, "Post Editor dialog|Post|Remove media")
		if err != nil {
			continue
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
		if postTok != "" && rmCount >= expectedPhotos {
			return postTok, nil
		}
	}
	return "", fmt.Errorf("post button did not become ready for %d photo(s)", expectedPhotos)
}

func (u *Uploader) waitForConfirmation(ctx context.Context) (string, error) {
	for range 35 {
		if err := u.Driver.Sleep(ctx, 600*time.Millisecond); err != nil {
			return "", err
		}
		ws, err := u.windowState(ctx, u.Target.WindowID, "earned points|See your posts|Done|Thank")
		if err != nil {
			continue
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
		if confirmed {
			return doneTok, nil
		}
	}
	return "", errors.New("upload confirmation dialog did not appear")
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

func (u *Uploader) listAppWindows(ctx context.Context) []BrowserWindow {
	var resp listWindowsResp
	if err := u.Driver.Call(ctx, "list_windows", map[string]any{"app": u.Target.AppName, "session": u.Session}, &resp); err != nil {
		return nil
	}
	return resp.Windows
}

func (u *Uploader) listWindowIDs(ctx context.Context) map[int]bool {
	wins := u.listAppWindows(ctx)
	ids := make(map[int]bool, len(wins))
	for _, w := range wins {
		ids[w.WindowID] = true
	}
	return ids
}

func (u *Uploader) windowState(ctx context.Context, wid int, query string) (*windowStateResp, error) {
	var resp windowStateResp
	err := u.Driver.Call(ctx, "get_window_state", map[string]any{
		"pid":                u.Target.PID,
		"window_id":          wid,
		"session":            u.Session,
		"query":              query,
		"tree_format":        "elements",
		"include_screenshot": false,
	}, &resp)
	return &resp, err
}

func (u *Uploader) clickToken(ctx context.Context, token string) error {
	return u.Driver.Call(ctx, "click", map[string]any{
		"element_token": token,
		"delivery_mode": "foreground",
		"session":       u.Session,
	}, nil)
}

func (u *Uploader) hotkey(ctx context.Context, wid int, keys []string) error {
	return u.Driver.Call(ctx, "hotkey", map[string]any{
		"pid":           u.Target.PID,
		"window_id":     wid,
		"keys":          keys,
		"delivery_mode": "foreground",
		"session":       u.Session,
	}, nil)
}

func (u *Uploader) pressKey(ctx context.Context, wid int, key string) error {
	return u.Driver.Call(ctx, "press_key", map[string]any{
		"pid":           u.Target.PID,
		"window_id":     wid,
		"key":           key,
		"delivery_mode": "foreground",
		"session":       u.Session,
	}, nil)
}
