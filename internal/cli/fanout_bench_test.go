package cli

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/thedavidweng/beli-cli/internal/beli"
)

func BenchmarkFetchProfileStats(b *testing.B) {
	client, closeFn := newFanoutBenchClient(b)
	defer closeFn()
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = fetchProfileStats(ctx, client, "user-1", 2026)
	}
}

func BenchmarkFetchPlaceInfo(b *testing.B) {
	client, closeFn := newFanoutBenchClient(b)
	defer closeFn()
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = fetchPlaceInfo(ctx, client, "user-1", 123, "RES")
	}
}

func newFanoutBenchClient(tb testing.TB) (client *beli.Client, closeFn func()) {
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
		AccessToken:    fanoutBenchToken(),
	})
	return client, server.Close
}

func fanoutBenchToken() string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d}`, time.Now().Add(time.Hour).Unix())))
	return header + "." + payload + ".signature"
}
