package beli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBookmarksEmptyBodyAndGuidesFlags(t *testing.T) {
	var gotGuideQuery string
	var addHit, removeHit bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/add-bookmark/":
			addHit = true
			w.WriteHeader(http.StatusOK)
		case "/api/remove-bookmark/":
			removeHit = true
			w.WriteHeader(http.StatusOK)
		case "/api/user-guide/":
			gotGuideQuery = r.URL.RawQuery
			_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(&ClientOptions{
		OnboardBaseURL: srv.URL,
		APIBaseURL:     srv.URL,
		AccessToken:    testJWT(t, time.Now().Add(10*time.Minute)),
	})

	if err := c.AddBookmark(context.Background(), "u-1", 42, "RES"); err != nil {
		t.Fatalf("AddBookmark: %v", err)
	}
	if err := c.RemoveBookmark(context.Background(), "u-1", 42, "RES"); err != nil {
		t.Fatalf("RemoveBookmark: %v", err)
	}
	if _, err := c.GetUserGuides(context.Background(), "u-1"); err != nil {
		t.Fatalf("GetUserGuides: %v", err)
	}
	if !addHit || !removeHit {
		t.Fatalf("expected bookmark hits: add=%v remove=%v", addHit, removeHit)
	}
	if !strings.Contains(gotGuideQuery, "supports_no_guide_category=true") || !strings.Contains(gotGuideQuery, "supports_collab_guides=true") {
		t.Fatalf("missing guide feature flags: %q", gotGuideQuery)
	}
}

func TestAddRankingSequenceAndUploadPhoto(t *testing.T) {
	var seenPaths []string
	var gotPhotoDesc, gotPhotoOrigin, gotPhotoUserAgent string
	var photoHits int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPaths = append(seenPaths, r.URL.Path)
		switch r.URL.Path {
		case "/api/add-ranking/", "/api/process-add-ranking/", "/api/check-share-post-rank/":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case "/api/user-business-photo/":
			photoHits++
			if photoHits == 1 {
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			gotPhotoDesc = r.FormValue("description")
			gotPhotoOrigin = r.Header.Get("Origin")
			gotPhotoUserAgent = r.Header.Get("User-Agent")
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 99})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(&ClientOptions{
		OnboardBaseURL: srv.URL,
		APIBaseURL:     srv.URL,
		AccessToken:    testJWT(t, time.Now().Add(10*time.Minute)),
	})

	val := 9.0
	if _, err := c.AddRanking(context.Background(), &AddRankingRequest{
		Category:   "RES",
		UserID:     "u-1",
		BusinessID: 100,
		Value:      &val,
	}); err != nil {
		t.Fatalf("AddRanking: %v", err)
	}
	if len(seenPaths) != 3 {
		t.Fatalf("expected 3 ranking steps, got %v", seenPaths)
	}

	img := filepath.Join(t.TempDir(), "dish.jpg")
	if err := os.WriteFile(img, []byte("fake-jpg"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.UploadPhoto(context.Background(), "u-1", 100, img, "Ramen", true); err != nil {
		t.Fatalf("UploadPhoto: %v", err)
	}
	if gotPhotoDesc != "Ramen" {
		t.Fatalf("expected photo description Ramen, got %q", gotPhotoDesc)
	}
	if gotPhotoOrigin != DefaultOrigin || gotPhotoUserAgent != DefaultUserAgent {
		t.Fatalf("unexpected upload headers: origin=%q user-agent=%q", gotPhotoOrigin, gotPhotoUserAgent)
	}
	if photoHits != 2 {
		t.Fatalf("expected upload retry after HTTP 429, got %d attempts", photoHits)
	}
}
