package gmaps

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/thedavidweng/beli-cli/internal/export"
)

type callBudgetDriver struct {
	*fakeDriver
	sleeps []time.Duration
}

func (d *callBudgetDriver) Sleep(_ context.Context, dur time.Duration) error {
	d.sleeps = append(d.sleeps, dur)
	return nil
}

func TestUploadCallBudget(t *testing.T) {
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
	drv := &callBudgetDriver{fakeDriver: &fakeDriver{
		windows:      []BrowserWindow{{PID: 100, WindowID: 10, AppName: "Dia", Title: "Personal", IsOnScreen: true}},
		whereVal:     "test-cafe-42",
		hasAddButton: true,
	}}
	u := &Uploader{
		Driver:    drv,
		Session:   "budget",
		Target:    BrowserTarget{AppName: "Dia", PID: 100, WindowID: 10},
		ExportDir: dir,
	}

	for i := range 2 {
		if i == 1 {
			drv.calls = nil
			drv.sleeps = nil
		}
		res := u.UploadPlace(context.Background(), &place)
		if res.Status != StatusUploaded {
			t.Fatalf("upload %d: expected uploaded, got %+v", i+1, res)
		}
	}

	const baselineCalls = 21
	const steadyStateCallFloor = 14
	calls := len(drv.calls)
	if calls > steadyStateCallFloor {
		t.Fatalf("steady-state Driver.Call count regression: got %d calls/upload, floor is %d (baseline %d)", calls, steadyStateCallFloor, baselineCalls)
	}
	reduction := 1 - float64(calls)/baselineCalls
	if reduction < 0.33 {
		t.Fatalf("Driver.Call reduction regressed: got %.1f%%, want at least 33%% (14-call readiness-checked interaction floor)", reduction*100)
	}

	var sleepBudget time.Duration
	for _, sleep := range drv.sleeps {
		sleepBudget += sleep
	}
	if sleepBudget != 0 {
		t.Fatalf("immediate-ready path requested sleep budget %s, want zero", sleepBudget)
	}
}
