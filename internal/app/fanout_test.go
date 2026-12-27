package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/thedavidweng/beli-cli/internal/beli"
)

func TestRunFanoutRunsAllTasks(t *testing.T) {
	var count atomic.Int32
	tasks := make([]func(), 16)
	for i := range tasks {
		tasks[i] = func() { count.Add(1) }
	}
	RunFanout(tasks...)
	if got := count.Load(); got != int32(len(tasks)) {
		t.Fatalf("expected %d tasks to run, got %d", len(tasks), got)
	}
}

func TestFetchProfileStatsPartialErrors(t *testing.T) {
	client, closeFn := newFanoutTestClient(t)
	defer closeFn()
	stats := FetchProfileStats(context.Background(), client, "user-1", 2026)
	if stats.UserID != "user-1" {
		t.Fatalf("expected user id to be preserved, got %q", stats.UserID)
	}
}

func TestFetchPlaceInfoShape(t *testing.T) {
	client, closeFn := newFanoutTestClient(t)
	defer closeFn()
	info := FetchPlaceInfo(context.Background(), client, "user-1", 123, "RES")
	if info["business_id"] != 123 {
		t.Fatalf("expected business_id 123, got %v", info["business_id"])
	}
	for _, key := range []string{"count_rated", "rec_score", "bookmark_status", "visit_dates", "tagged_users", "friend_notes", "friends_bookmarked", "recommended_dishes"} {
		if _, ok := info[key]; !ok {
			t.Fatalf("missing key %q in place info", key)
		}
	}
}

func TestFetchReferrals(t *testing.T) {
	client, closeFn := newFanoutTestClient(t)
	defer closeFn()
	link, remaining, err := FetchReferrals(context.Background(), client, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if link != "https://example.com/ref" || remaining != 1 {
		t.Fatalf("unexpected referral data: link %q remaining %d", link, remaining)
	}
}

func TestFetchBookmarksByCategoriesCancelsRemaining(t *testing.T) {
	barStarted := make(chan struct{})
	barCanceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("category") {
		case "BAR":
			close(barStarted)
			select {
			case <-r.Context().Done():
				close(barCanceled)
			case <-time.After(2 * time.Second):
				_, _ = fmt.Fprint(w, `{"results":[]}`)
			}
		case "RES":
			<-barStarted
			w.WriteHeader(http.StatusInternalServerError)
		default:
			_, _ = fmt.Fprint(w, `{"results":[]}`)
		}
	}))
	defer server.Close()
	client := beli.NewClient(&beli.ClientOptions{
		OnboardBaseURL: server.URL,
		APIBaseURL:     server.URL,
		MinInterval:    0,
		AccessToken:    fanoutTestToken(),
	})
	_, err := FetchBookmarksByCategories(context.Background(), client, "user-1", []string{"BAR", "RES"})
	if err == nil {
		t.Fatal("expected category failure")
	}
	select {
	case <-barCanceled:
	case <-time.After(time.Second):
		t.Fatal("in-flight category request was not canceled")
	}
}

func BenchmarkFetchProfileStats(b *testing.B) {
	client, closeFn := newFanoutTestClient(b)
	defer closeFn()
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = FetchProfileStats(ctx, client, "user-1", 2026)
	}
}

func BenchmarkFetchPlaceInfo(b *testing.B) {
	client, closeFn := newFanoutTestClient(b)
	defer closeFn()
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = FetchPlaceInfo(ctx, client, "user-1", 123, "RES")
	}
}

func newFanoutTestClient(tb testing.TB) (client *beli.Client, closeFn func()) {
	tb.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(10 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		path := r.URL.Path
		switch {
		case strings.Contains(path, "app-rank"), strings.Contains(path, "count-ranked-this-year"), strings.Contains(path, "follow-count"), strings.Contains(path, "invites-remaining"):
			_, _ = fmt.Fprint(w, "1")
		case strings.Contains(path, "business-count-rated"), strings.Contains(path, "count-app-notification-unread"):
			_, _ = fmt.Fprint(w, `{"count":1}`)
		case strings.Contains(path, "visit-dates-on-business"):
			_, _ = fmt.Fprint(w, `{"visit_dates":[]}`)
		case strings.Contains(path, "user-referral-link"):
			_, _ = fmt.Fprint(w, `{"referral_link":"https://example.com/ref"}`)
		default:
			_, _ = fmt.Fprint(w, `{}`)
		}
	}))
	client = beli.NewClient(&beli.ClientOptions{
		OnboardBaseURL: server.URL,
		APIBaseURL:     server.URL,
		MinInterval:    0,
		AccessToken:    fanoutTestToken(),
	})
	return client, server.Close
}

func fanoutTestToken() string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d}`, time.Now().Add(time.Hour).Unix())))
	return header + "." + payload + ".signature"
}
