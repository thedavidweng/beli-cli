package gmaps

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/thedavidweng/beli-cli/internal/export"
)

func benchmarkFilterQueue(b *testing.B, opts QueueOptions) {
	places := make([]export.PlaceExport, 1000)
	for i := range places {
		places[i] = export.PlaceExport{
			BusinessID: i + 1,
			Name:       fmt.Sprintf("Place %d", i),
			Category:   "RES",
			PhotoDir:   fmt.Sprintf("photos/place-%d", i+1),
			Photos:     []export.PhotoExport{{ID: i + 1}},
		}
		if i%7 == 0 {
			places[i].Notes = "review text"
		}
	}
	ds := &export.Dataset{Places: places}
	done := map[int]bool{2: true, 10: true, 100: true}

	b.ReportAllocs()
	for b.Loop() {
		_ = FilterQueue(ds, done, opts)
	}
}

func BenchmarkFilterQueue(b *testing.B) {
	benchmarkFilterQueue(b, QueueOptions{PhotosOnly: true, Category: "res"})
}

func BenchmarkFilterQueueLimited(b *testing.B) {
	benchmarkFilterQueue(b, QueueOptions{PhotosOnly: true, Category: "res", Limit: 100})
}

func BenchmarkUploadPlace(b *testing.B) {
	dir := b.TempDir()
	photoDir := filepath.Join(dir, "photos", "test-cafe-42")
	if err := os.MkdirAll(photoDir, 0o755); err != nil {
		b.Fatal(err)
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
		Session:   "bench",
		Target:    BrowserTarget{AppName: "Dia", PID: 100, WindowID: 10},
		ExportDir: dir,
	}
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		res := u.UploadPlace(ctx, &place)
		if res.Status != StatusUploaded {
			b.Fatalf("expected uploaded, got %+v", res)
		}
	}
}
