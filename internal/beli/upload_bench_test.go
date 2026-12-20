package beli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func BenchmarkUploadPhoto8MiB(b *testing.B) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/user-business-photo/" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		_ = r.Body.Close()
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 99})
	}))
	defer srv.Close()

	photoPath := filepath.Join(b.TempDir(), "photo.bin")
	photo, err := os.Create(photoPath)
	if err != nil {
		b.Fatal(err)
	}
	if err := photo.Truncate(8 << 20); err != nil {
		_ = photo.Close()
		b.Fatal(err)
	}
	if err := photo.Close(); err != nil {
		b.Fatal(err)
	}

	c := NewClient(&ClientOptions{
		OnboardBaseURL: srv.URL,
		APIBaseURL:     srv.URL,
		AccessToken:    benchJWT(time.Now().Add(time.Hour)),
	})
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := c.UploadPhoto(ctx, "u-1", 100, photoPath, "", false); err != nil {
			b.Fatal(err)
		}
	}
}
