package beli

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestPaginatedPrefetchPreservesOrderAndBoundsConcurrency(t *testing.T) {
	const pages = 12
	var inflight atomic.Int32
	var maxInflight atomic.Int32
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, err := strconv.Atoi(r.URL.Query().Get("page"))
		if err != nil || page < 1 {
			page = 1
		}
		cur := inflight.Add(1)
		for {
			maxSeen := maxInflight.Load()
			if cur <= maxSeen || maxInflight.CompareAndSwap(maxSeen, cur) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
		defer inflight.Add(-1)

		var next any
		if page < pages {
			next = srv.URL + "/api/datauserbusinesstext-sparse/?page=" + strconv.Itoa(page+1)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"count":   pages,
			"next":    next,
			"results": []TextNote{{ID: page, Value: strconv.Itoa(page)}},
		})
	}))
	defer srv.Close()

	c := NewClient(&ClientOptions{
		OnboardBaseURL: srv.URL,
		APIBaseURL:     srv.URL,
		AccessToken:    testJWT(t, time.Now().Add(time.Hour)),
	})
	notes, err := c.GetUserNotes(context.Background(), "u-1", "NOTES")
	if err != nil {
		t.Fatalf("GetUserNotes: %v", err)
	}
	if len(notes) != pages {
		t.Fatalf("expected %d notes, got %d", pages, len(notes))
	}
	for i, note := range notes {
		if note.ID != i+1 {
			t.Fatalf("order mismatch at %d: %+v", i, note)
		}
	}
	if got := maxInflight.Load(); got < 2 || got > maxReadBurst {
		t.Fatalf("expected bounded parallel prefetch within [2,%d], got %d", maxReadBurst, got)
	}
}

func TestPaginationFallsBackForUnnumberedNext(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/datauserbusinesstext-sparse/":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count":   2,
				"next":    srv.URL + "/api/unnumbered-next/",
				"results": []TextNote{{ID: 1, Value: "first"}},
			})
		case "/api/unnumbered-next/":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count":   2,
				"next":    nil,
				"results": []TextNote{{ID: 2, Value: "second"}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(&ClientOptions{
		OnboardBaseURL: srv.URL,
		APIBaseURL:     srv.URL,
		AccessToken:    testJWT(t, time.Now().Add(time.Hour)),
	})
	notes, err := c.GetUserNotes(context.Background(), "u-1", "NOTES")
	if err != nil {
		t.Fatalf("GetUserNotes: %v", err)
	}
	if len(notes) != 2 || notes[0].Value != "first" || notes[1].Value != "second" {
		t.Fatalf("unexpected notes: %+v", notes)
	}
}

func TestNumberedPageTemplatePreservesQueryOrder(t *testing.T) {
	raw := "https://example.com/api/get-ranking/?user=u-1&category=RES&page=2"
	template, ok := splitPageURLTemplate(raw)
	if !ok || template.current != 2 {
		t.Fatalf("splitPageURLTemplate ok=%v current=%d", ok, template.current)
	}
	want := "https://example.com/api/get-ranking/?user=u-1&category=RES&page=3"
	if got := template.url(3); got != want {
		t.Fatalf("query order changed: got %q want %q", got, want)
	}
}

func TestPrefetchNumberedPagesReturnsCancellation(t *testing.T) {
	template, ok := splitPageURLTemplate("https://example.com/api/items/?page=2")
	if !ok {
		t.Fatal("invalid page template")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	c := NewClient(&ClientOptions{
		OnboardBaseURL: "https://example.com",
		APIBaseURL:     "https://example.com",
		AccessToken:    testJWT(t, time.Now().Add(time.Hour)),
	})
	_, err := prefetchNumberedPages[TextNote](ctx, c, template, 2, 3)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}

func TestAdaptiveAdmissionThrottlesAndRecovers(t *testing.T) {
	a := newAdaptiveAdmission()
	if got := a.currentLimit(); got != defaultReadBurst {
		t.Fatalf("initial limit = %d, want %d", got, defaultReadBurst)
	}

	release, err := a.acquire(context.Background(), 0)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	release(admissionThrottled)
	if got := a.currentLimit(); got != defaultReadBurst/2 {
		t.Fatalf("throttled limit = %d, want %d", got, defaultReadBurst/2)
	}

	release, err = a.acquire(context.Background(), 0)
	if err != nil {
		t.Fatalf("acquire after throttle: %v", err)
	}
	release(admissionSuccess)
	if got := a.currentLimit(); got != defaultReadBurst/2+1 {
		t.Fatalf("recovered limit = %d, want %d", got, defaultReadBurst/2+1)
	}
}
