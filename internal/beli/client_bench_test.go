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

func BenchmarkUnmarshalPhotos1000(b *testing.B) {
	var raw bytes.Buffer
	raw.WriteByte('[')
	for i := 0; i < 1000; i++ {
		if i > 0 {
			raw.WriteByte(',')
		}
		favorite := "true"
		switch i % 4 {
		case 0:
			favorite = `"true"`
		case 1:
			favorite = "false"
		case 2:
			favorite = "null"
		case 3:
			favorite = `"false"`
		}
		raw.WriteString(`{"id":`)
		raw.WriteString(strconv.Itoa(i + 1))
		raw.WriteString(`,"image":"https://cdn.example.com/full.jpg","thumbnail":"https://cdn.example.com/thumb.jpg","bb_image":"https://cdn.example.com/bb-full.jpg","bb_thumbnail":"https://cdn.example.com/bb-thumb.jpg","description":"bench photo","order":1,"favorite_dish":`)
		raw.WriteString(favorite)
		raw.WriteString(`,"created_dt":"2026-01-01T00:00:00Z","status":"ACTIVE","user":"u-1","business":100}`)
	}
	raw.WriteByte(']')
	payload := raw.Bytes()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var photos []Photo
		if err := json.Unmarshal(payload, &photos); err != nil {
			b.Fatal(err)
		}
		if len(photos) != 1000 {
			b.Fatalf("expected 1000 photos, got %d", len(photos))
		}
	}
}

func BenchmarkReadResponseSnippet(b *testing.B) {
	payload := bytes.Repeat([]byte("x"), 301)
	body := bytes.NewReader(payload)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		body.Reset(payload)
		if got := readResponseSnippet(body); len(got) != 300 {
			b.Fatalf("expected 300-byte snippet, got %d", len(got))
		}
	}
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
