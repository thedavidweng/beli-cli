package beli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"
)

func BenchmarkGetUserNotesPaginated24(b *testing.B) {
	const latency = 10 * time.Millisecond
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/datauserbusinesstext-sparse/" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		page, err := strconv.Atoi(r.URL.Query().Get("page"))
		if err != nil || page < 1 {
			page = 1
		}
		time.Sleep(latency)
		var next any
		if page < 24 {
			next = srv.URL + "/api/datauserbusinesstext-sparse/?page=" + strconv.Itoa(page+1)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"count":   24,
			"next":    next,
			"results": []TextNote{{ID: page, Business: page, Value: strconv.Itoa(page)}},
		})
	}))
	defer srv.Close()

	c := NewClient(&ClientOptions{
		OnboardBaseURL: srv.URL,
		APIBaseURL:     srv.URL,
		AccessToken:    benchJWT(time.Now().Add(time.Hour)),
	})
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		notes, err := c.GetUserNotes(ctx, "u-1", "NOTES")
		if err != nil {
			b.Fatal(err)
		}
		if len(notes) != 24 {
			b.Fatalf("expected 24 notes, got %d", len(notes))
		}
	}
}

func BenchmarkPageURLTemplate(b *testing.B) {
	raw := "https://example.com/api/get-ranking/?user=u-1&category=RES&page=2"

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		template, ok := splitPageURLTemplate(raw)
		if !ok {
			b.Fatal("invalid page template")
		}
		for page := 2; page <= 24; page++ {
			if got := template.url(page); got == "" {
				b.Fatalf("empty page URL at page %d", page)
			}
		}
	}
}

func BenchmarkPacedFanout8(b *testing.B) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/user-scores/u-1/" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode([]Score{})
	}))
	defer srv.Close()

	c := NewClient(&ClientOptions{
		OnboardBaseURL: srv.URL,
		APIBaseURL:     srv.URL,
		AccessToken:    benchJWT(time.Now().Add(time.Hour)),
		MinInterval:    20 * time.Millisecond,
	})
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var wg sync.WaitGroup
		errs := make(chan error, 8)
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := c.GetUserScores(ctx, "u-1")
				errs <- err
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				b.Fatal(err)
			}
		}
	}
}
