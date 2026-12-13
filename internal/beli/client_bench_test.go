package beli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func benchJWT(exp time.Time) string {
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256"}`))
	body, _ := json.Marshal(map[string]any{"user_id": "u-1", "exp": exp.Unix()})
	return hdr + "." + base64.RawURLEncoding.EncodeToString(body) + ".sig"
}

func BenchmarkClientDoJSON(b *testing.B) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"value": "ok"})
	}))
	defer srv.Close()

	c := NewClient(&ClientOptions{
		OnboardBaseURL: srv.URL,
		APIBaseURL:     srv.URL,
		AccessToken:    benchJWT(time.Now().Add(time.Hour)),
	})
	procs := runtime.GOMAXPROCS(0)
	b.SetParallelism((32 + procs - 1) / procs)
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		var out struct {
			Value string `json:"value"`
		}
		for pb.Next() {
			if err := c.doJSON(context.Background(), http.MethodGet, srv.URL+"/api/bench/", nil, true, &out); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkClientDownloadFileConcurrent(b *testing.B) {
	payload := bytes.Repeat([]byte("0123456789abcdef"), 4096)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	c := NewClient(&ClientOptions{OnboardBaseURL: srv.URL, APIBaseURL: srv.URL})
	dir := b.TempDir()
	procs := runtime.GOMAXPROCS(0)
	b.SetParallelism((32 + procs - 1) / procs)
	var nextWorker atomic.Int64

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		id := nextWorker.Add(1)
		dst := filepath.Join(dir, "download-"+strconv.FormatInt(id, 10)+".bin")
		for pb.Next() {
			_ = os.Remove(dst)
			downloaded, err := c.DownloadFile(context.Background(), srv.URL+"/photo.jpg", dst)
			if err != nil {
				b.Fatal(err)
			}
			if !downloaded {
				b.Fatal("download unexpectedly skipped")
			}
		}
	})
}
