package gmaps

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/thedavidweng/beli-cli/internal/export"
)

type fakeDriver struct {
	calls             []string
	openedURLs        []string
	copied            []string
	windows           []BrowserWindow
	openStage         int
	whereVal          string
	hasAddButton      bool
	noInitialAddFrame bool
	frameAfterScroll  bool
	scrollCount       int
	clickedTokens     []string
}

func (f *fakeDriver) Call(_ context.Context, tool string, args, out any) error {
	f.calls = append(f.calls, tool)
	rawArgs, _ := json.Marshal(args)
	var m map[string]any
	_ = json.Unmarshal(rawArgs, &m)

	var resp any
	switch tool {
	case "list_windows":
		wins := append([]BrowserWindow(nil), f.windows...)
		if f.openStage >= 1 {
			wins = append(wins, BrowserWindow{PID: 100, WindowID: 200, AppName: "Dia", Title: "Open", IsOnScreen: true})
		}
		if f.openStage >= 2 {
			wins = append(wins, BrowserWindow{PID: 100, WindowID: 201, AppName: "Dia", Title: "", IsOnScreen: true})
		}
		resp = listWindowsResp{Windows: wins}
	case "get_window_state":
		q, _ := m["query"].(string)
		widFloat, _ := m["window_id"].(float64)
		wid := int(widFloat)
		enabled := true
		switch {
		case wid == 200 && strings.Contains(q, "Where:"):
			els := []axElement{{Role: "AXPopUpButton", Label: "Where:", Value: f.whereVal}}
			if strings.Contains(q, "OKButton") {
				els = append(els, axElement{Role: "AXButton", Label: "Open", Enabled: &enabled, ElementToken: "s:ok"})
			}
			resp = windowStateResp{Elements: els}
		case wid == 200 && strings.Contains(q, "OKButton"):
			resp = windowStateResp{Elements: []axElement{
				{Role: "AXButton", Label: "Open", Enabled: &enabled, ElementToken: "s:ok"},
			}}
		case wid == 200 && strings.Contains(q, "CancelButton"):
			resp = windowStateResp{Elements: []axElement{
				{Role: "AXButton", Label: "Cancel", ElementToken: "s:cancel"},
			}}
		case strings.Contains(q, "CloseButton|Cancel"):
			resp = windowStateResp{Elements: []axElement{
				{Role: "AXButton", Label: "Close", ElementToken: "s:close-sheet"},
			}}
		case strings.Contains(q, "Add photos & videos"):
			els := []axElement{{Role: "AXWebArea", Label: "Test Cafe - Google Maps"}}
			if f.hasAddButton {
				var frame *axFrame
				if !f.noInitialAddFrame || (f.frameAfterScroll && f.scrollCount > 0) {
					frame = &axFrame{X: 10, Y: 10, W: 100, H: 40}
				}
				els = append(els, axElement{
					Role: "AXButton", Label: "Add photos & videos", ElementToken: "s:add",
					Frame: frame,
				})
			}
			resp = windowStateResp{Elements: els}
		case strings.Contains(q, "Post Editor dialog"):
			resp = windowStateResp{Elements: []axElement{
				{Role: "AXButton", Label: "Remove media", ElementToken: "s:rm1"},
				{Role: "AXButton", Label: "Remove media", ElementToken: "s:rm2"},
				{Role: "AXButton", Label: "Post", Enabled: &enabled, ElementToken: "s:post"},
			}}
		case strings.Contains(q, "earned points"):
			resp = windowStateResp{Elements: []axElement{
				{Role: "AXStaticText", Value: "You've earned points for helping others"},
				{Role: "AXButton", Label: "Done", ElementToken: "s:done"},
			}}
		default:
			resp = windowStateResp{Elements: []axElement{{Role: "AXWebArea", Label: "Test Cafe - Google Maps"}}}
		}
	case "scroll":
		f.scrollCount++
	case "click":
		tok, _ := m["element_token"].(string)
		f.clickedTokens = append(f.clickedTokens, tok)
		if tok == "s:add" {
			f.openStage = 1
		}
		if tok == "s:ok" || tok == "s:cancel" {
			f.openStage = 0
		}
	case "hotkey":
		if ks, ok := m["keys"].([]any); ok && len(ks) == 3 {
			f.openStage = 2
		}
	case "press_key":
		if k, _ := m["key"].(string); k == "Return" && f.openStage == 2 {
			f.openStage = 1
		}
	}

	if out != nil && resp != nil {
		b, err := json.Marshal(resp)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, out)
	}
	return nil
}

func (f *fakeDriver) OpenURL(_ context.Context, _, rawURL string) error {
	f.openedURLs = append(f.openedURLs, rawURL)
	return nil
}

func (f *fakeDriver) CopyClipboard(_ context.Context, text string) error {
	f.copied = append(f.copied, text)
	return nil
}

func (f *fakeDriver) Sleep(context.Context, time.Duration) error { return nil }

func TestFilterQueueSkipsNotesAndDoneByDefault(t *testing.T) {
	ds := &export.Dataset{
		Places: []export.PlaceExport{
			{BusinessID: 1, Name: "Done Place", Category: "RES", PhotoDir: "photos/done-1", Photos: []export.PhotoExport{{ID: 1}}},
			{BusinessID: 2, Name: "Real Review", Category: "RES", Notes: "Loved it", PhotoDir: "photos/review-2", Photos: []export.PhotoExport{{ID: 2}}},
			{BusinessID: 3, Name: "Photo Only", Category: "RES", PhotoDir: "photos/photo-3", Photos: []export.PhotoExport{{ID: 3}}},
			{BusinessID: 4, Name: "No Photos", Category: "COF"},
			{BusinessID: 5, Name: "Cafe Photo", Category: "COF", PhotoDir: "photos/cafe-5", Photos: []export.PhotoExport{{ID: 5}}},
		},
	}
	done := map[int]bool{1: true}

	got := FilterQueue(ds, done, QueueOptions{PhotosOnly: true})
	if len(got) != 2 || got[0].BusinessID != 3 || got[1].BusinessID != 5 {
		t.Fatalf("unexpected default photos-only queue: %+v", got)
	}

	gotAll := FilterQueue(ds, done, QueueOptions{PhotosOnly: false, Limit: 2})
	if len(gotAll) != 2 || gotAll[0].BusinessID != 2 || gotAll[1].BusinessID != 3 {
		t.Fatalf("unexpected photos-only=false queue: %+v", gotAll)
	}

	gotCat := FilterQueue(ds, done, QueueOptions{PhotosOnly: true, Category: "COF"})
	if len(gotCat) != 1 || gotCat[0].BusinessID != 5 {
		t.Fatalf("unexpected category queue: %+v", gotCat)
	}
}

func TestDetectBrowserIgnoresUtilityWindows(t *testing.T) {
	drv := &fakeDriver{
		windows: []BrowserWindow{
			{PID: 50, WindowID: 1, AppName: "Google Chrome", Title: "Bitwarden", IsOnScreen: true},
			{PID: 50, WindowID: 2, AppName: "Google Chrome", Title: "Google Maps", IsOnScreen: true},
		},
	}
	drv.windows[0].Bounds.Width, drv.windows[0].Bounds.Height = 400, 500
	drv.windows[1].Bounds.Width, drv.windows[1].Bounds.Height = 1400, 900

	target, err := DetectBrowser(context.Background(), drv, "s", "")
	if err != nil {
		t.Fatalf("DetectBrowser: %v", err)
	}
	if target.AppName != "Google Chrome" || target.WindowID != 2 {
		t.Fatalf("unexpected target: %+v", target)
	}
}

func TestUploadPlaceSuccessAndSafetyGuards(t *testing.T) {
	dir := t.TempDir()
	photoDir := filepath.Join(dir, "photos", "test-cafe-42")
	if err := os.MkdirAll(photoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	place := export.PlaceExport{
		BusinessID:    42,
		Name:          "Test Cafe",
		PhotoDir:      "photos/test-cafe-42",
		Photos:        []export.PhotoExport{{ID: 1}, {ID: 2}},
		GoogleMapsURL: "https://www.google.com/maps/search/?api=1&query=Test+Cafe&query_place_id=ChIJ1",
	}

	drv := &fakeDriver{
		windows:      []BrowserWindow{{PID: 100, WindowID: 10, AppName: "Dia", Title: "Personal", IsOnScreen: true}},
		whereVal:     "test-cafe-42",
		hasAddButton: true,
	}
	u := &Uploader{
		Driver:    drv,
		Session:   "test",
		Target:    BrowserTarget{AppName: "Dia", PID: 100, WindowID: 10},
		ExportDir: dir,
	}

	res := u.UploadPlace(context.Background(), &place)
	if res.Status != StatusUploaded || res.Photos != 2 {
		t.Fatalf("expected uploaded, got %+v", res)
	}

	drvMismatch := &fakeDriver{
		windows:      drv.windows,
		whereVal:     "wrong-folder-999",
		hasAddButton: true,
	}
	u.Driver = drvMismatch
	resMismatch := u.UploadPlace(context.Background(), &place)
	if resMismatch.Status != StatusFailed || !strings.Contains(resMismatch.Detail, "folder mismatch") {
		t.Fatalf("expected folder mismatch failure, got %+v", resMismatch)
	}

	drvNoBtn := &fakeDriver{
		windows:      drv.windows,
		whereVal:     "test-cafe-42",
		hasAddButton: false,
	}
	u.Driver = drvNoBtn
	resSkip := u.UploadPlace(context.Background(), &place)
	if resSkip.Status != StatusSkipped {
		t.Fatalf("expected skipped when button missing, got %+v", resSkip)
	}
}

func TestScrollButtonIntoView(t *testing.T) {
	drv := &fakeDriver{
		hasAddButton:      true,
		noInitialAddFrame: true,
		frameAfterScroll:  true,
	}
	u := &Uploader{
		Driver:  drv,
		Session: "test",
		Target:  BrowserTarget{AppName: "Dia", PID: 100, WindowID: 10},
	}
	initial := &axElement{Role: "AXButton", Label: "Add photos & videos", ElementToken: "s:add"}

	got, err := u.scrollButtonIntoView(context.Background(), initial, "", defaultUploadSteps.scrollButton)
	if err != nil {
		t.Fatalf("scrollButtonIntoView: %v", err)
	}
	if got.Frame == nil {
		t.Fatalf("expected framed button after scroll: %+v", got)
	}
	if drv.scrollCount == 0 {
		t.Fatal("expected scroll RPC")
	}
}

func TestCloseStraySheetsDismissesUntitledSheet(t *testing.T) {
	drv := &fakeDriver{
		windows: []BrowserWindow{
			{PID: 100, WindowID: 201, AppName: "Dia", Title: "", IsOnScreen: true},
		},
	}
	u := &Uploader{
		Driver:  drv,
		Session: "test",
		Target:  BrowserTarget{AppName: "Dia", PID: 100, WindowID: 10},
	}

	u.closeStraySheets(context.Background())
	for _, tok := range drv.clickedTokens {
		if tok == "s:close-sheet" {
			return
		}
	}
	t.Fatalf("expected stray sheet close click, got %v", drv.clickedTokens)
}

func TestFolderMatchesUnicodeNormalizationSuffix(t *testing.T) {
	nfd := "Café-42"
	nfc := "Café-42"
	if nfd == nfc {
		t.Fatal("test strings unexpectedly equal")
	}
	if !folderMatches(nfd, nfc, 42) {
		t.Fatalf("expected APFS normalization-tolerant match for %q and %q", nfd, nfc)
	}
	if folderMatches("other-42", nfc, 0) {
		t.Fatal("business ID zero must not enable suffix matching")
	}
	if folderMatches("other-43", nfc, 42) {
		t.Fatal("different suffixes must not match")
	}
}

type contextSleepDriver struct {
	*fakeDriver
}

func (d *contextSleepDriver) Sleep(ctx context.Context, _ time.Duration) error {
	return ctx.Err()
}

func TestPollingExitsOnCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	drv := &contextSleepDriver{fakeDriver: &fakeDriver{}}
	u := &Uploader{
		Driver:  drv,
		Session: "test",
		Target:  BrowserTarget{AppName: "Dia", PID: 100, WindowID: 10},
	}

	_, err := u.waitForPostReady(ctx, 1, defaultUploadSteps.postReady)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestQueueStringHelpersPreserveUnicodeSemantics(t *testing.T) {
	values := []string{"", " ", "\t\n", " x ", "x", "café", "\u00a0", "\u2003x\u2003", "\x00", "é "}
	for _, value := range values {
		if got, want := blankString(value), strings.TrimSpace(value) == ""; got != want {
			t.Errorf("blankString(%q)=%v, want %v", value, got, want)
		}
	}
	for _, a := range values {
		for _, b := range values {
			if got, want := equalFold(a, b), strings.EqualFold(a, b); got != want {
				t.Errorf("equalFold(%q, %q)=%v, want %v", a, b, got, want)
			}
		}
	}
	if !equalFold("ſ", "s") || !equalFold("res", "RES") {
		t.Error("equalFold must preserve Unicode and ASCII case folding")
	}
}
