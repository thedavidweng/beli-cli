package beli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testJWT(t testing.TB, exp time.Time) string {
	t.Helper()
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256"}`))
	body, err := json.Marshal(map[string]any{"user_id": "u-1", "exp": exp.Unix()})
	if err != nil {
		t.Fatal(err)
	}
	return hdr + "." + base64.RawURLEncoding.EncodeToString(body) + ".sig"
}

func TestClientLoginAndHeaders(t *testing.T) {
	var gotOrigin, gotUA, gotEmail string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotOrigin = r.Header.Get("Origin")
		gotUA = r.Header.Get("User-Agent")
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotEmail = body["email"]
		_ = json.NewEncoder(w).Encode(TokenPair{Access: "acc", Refresh: "ref"})
	}))
	defer srv.Close()

	c := NewClient(&ClientOptions{OnboardBaseURL: srv.URL, APIBaseURL: srv.URL})
	pair, err := c.Login(context.Background(), "user@example.com", "pw")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if pair.Access != "acc" || pair.Refresh != "ref" {
		t.Fatalf("unexpected tokens: %+v", pair)
	}
	if gotOrigin != DefaultOrigin || gotUA == "" || gotEmail != "user@example.com" {
		t.Fatalf("unexpected headers/body: origin=%q ua=%q email=%q", gotOrigin, gotUA, gotEmail)
	}
}

func TestClientAutoRefreshAndPagination(t *testing.T) {
	freshToken := testJWT(t, time.Now().Add(15*time.Minute))
	expiredToken := testJWT(t, time.Now().Add(-5*time.Minute))
	var refreshes atomic.Int32

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/token/refresh/":
			refreshes.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]string{"access": freshToken})
		case "/api/datauserbusinesstext-sparse/":
			if r.Header.Get("Authorization") != "Bearer "+freshToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if r.URL.Query().Get("page") == "2" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"count":   2,
					"next":    nil,
					"results": []TextNote{{ID: 2, Business: 20, Value: "second"}},
				})
				return
			}
			next := srv.URL + "/api/datauserbusinesstext-sparse/?page=2"
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count":   2,
				"next":    next,
				"results": []TextNote{{ID: 1, Business: 10, Value: "first"}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var updatedAccess string
	c := NewClient(&ClientOptions{
		OnboardBaseURL: srv.URL,
		APIBaseURL:     srv.URL,
		AccessToken:    expiredToken,
		RefreshToken:   "ref-1",
		OnTokenUpdate:  func(a, _ string) { updatedAccess = a },
	})

	notes, err := c.GetUserNotes(context.Background(), "u-1", "NOTES")
	if err != nil {
		t.Fatalf("GetUserNotes: %v", err)
	}
	if refreshes.Load() != 1 || updatedAccess != freshToken {
		t.Fatalf("expected 1 token refresh, got %d", refreshes.Load())
	}
	if len(notes) != 2 || notes[0].Value != "first" || notes[1].Value != "second" {
		t.Fatalf("unexpected notes: %+v", notes)
	}
}

func TestConcurrentAccessTokenRefresh(t *testing.T) {
	freshToken := testJWT(t, time.Now().Add(15*time.Minute))
	expiredToken := testJWT(t, time.Now().Add(-5*time.Minute))
	var refreshes atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/token/refresh/":
			refreshes.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]string{"access": freshToken})
		case "/api/user-scores/u-1/":
			if r.Header.Get("Authorization") != "Bearer "+freshToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode([]Score{})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(&ClientOptions{
		OnboardBaseURL: srv.URL,
		APIBaseURL:     srv.URL,
		AccessToken:    expiredToken,
		RefreshToken:   "ref-1",
	})

	const callers = 32
	errs := make(chan error, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := c.GetUserScores(context.Background(), "u-1")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("GetUserScores: %v", err)
		}
	}
	if got := refreshes.Load(); got != 1 {
		t.Fatalf("expected 1 refresh for concurrent callers, got %d", got)
	}
}

func TestDownloadFileSkipsExisting(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("jpeg-bytes"))
	}))
	defer srv.Close()

	c := NewClient(&ClientOptions{OnboardBaseURL: srv.URL, APIBaseURL: srv.URL})
	dst := filepath.Join(t.TempDir(), "photos", "a.jpg")

	downloaded, err := c.DownloadFile(context.Background(), srv.URL+"/a.jpg", dst)
	if err != nil || !downloaded {
		t.Fatalf("first download: downloaded=%v err=%v", downloaded, err)
	}
	downloaded, err = c.DownloadFile(context.Background(), srv.URL+"/a.jpg", dst)
	if err != nil || downloaded {
		t.Fatalf("second download should skip: downloaded=%v err=%v", downloaded, err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 HTTP hit, got %d", hits.Load())
	}
	data, err := os.ReadFile(dst)
	if err != nil || string(data) != "jpeg-bytes" {
		t.Fatalf("unexpected file content: %q (%v)", string(data), err)
	}
}

func TestScoreLabelUnmarshal(t *testing.T) {
	raw := `[{"business_id":1,"category":"RES","value":9.1,"labels":[{"name":"Afternoon Tea","internal_url":"/playlist/1"},"Brunch"]}]`
	var scores []Score
	if err := json.Unmarshal([]byte(raw), &scores); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if len(scores) != 1 || len(scores[0].Labels) != 2 || scores[0].Labels[0] != "Afternoon Tea" || scores[0].Labels[1] != "Brunch" {
		t.Fatalf("unexpected labels: %+v", scores)
	}
}

func TestLabelUnmarshalEdges(t *testing.T) {
	tests := []struct {
		raw  string
		want Label
	}{
		{`"  Brunch  "`, "Brunch"},
		{`"Caf\u00e9"`, "Café"},
		{`{"name":"  Omakase  "}`, "Omakase"},
		{`null`, ""},
	}
	for _, tc := range tests {
		var got Label
		if err := json.Unmarshal([]byte(tc.raw), &got); err != nil {
			t.Fatalf("Unmarshal %s: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("Unmarshal %s: got %q want %q", tc.raw, got, tc.want)
		}
	}
}

func TestFlexBoolUnmarshal(t *testing.T) {
	tests := []struct {
		raw  string
		want FlexBool
	}{
		{`true`, true},
		{`false`, false},
		{`null`, false},
		{`"true"`, true},
		{`" false  "`, false},
		{`"FALSE"`, false},
		{`"\u0066alse"`, false},
		{`"yes"`, true},
		{`""`, false},
	}
	for _, tc := range tests {
		var got FlexBool
		if err := json.Unmarshal([]byte(tc.raw), &got); err != nil {
			t.Fatalf("Unmarshal %s: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("Unmarshal %s: got %v want %v", tc.raw, got, tc.want)
		}
	}
}

func TestGetLoggedInDecodeShapes(t *testing.T) {
	tests := []struct {
		name    string
		payload string
	}{
		{"envelope", `{"results":[{"id":"u-1","username":"davy"}]}`},
		{"bare user", `{"id":"u-1","username":"davy"}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(tc.payload))
			}))
			defer srv.Close()

			c := NewClient(&ClientOptions{
				OnboardBaseURL: srv.URL,
				APIBaseURL:     srv.URL,
				AccessToken:    testJWT(t, time.Now().Add(10*time.Minute)),
			})
			user, err := c.GetLoggedIn(context.Background())
			if err != nil {
				t.Fatalf("GetLoggedIn: %v", err)
			}
			if user.ID != "u-1" || user.Username != "davy" {
				t.Fatalf("unexpected user: %+v", user)
			}
		})
	}
}

func TestGetLoggedInRejectsEnvelopeUserWithoutID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"results":[{"username":"davy"}]}`))
	}))
	defer srv.Close()

	c := NewClient(&ClientOptions{
		OnboardBaseURL: srv.URL,
		APIBaseURL:     srv.URL,
		AccessToken:    testJWT(t, time.Now().Add(10*time.Minute)),
	})
	if _, err := c.GetLoggedIn(context.Background()); err == nil {
		t.Fatal("expected missing-id error")
	}
}

func TestGetRankingsPreservesQueryParamOrder(t *testing.T) {
	var rawQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawQuery = r.URL.RawQuery
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []Ranking{}})
	}))
	defer srv.Close()

	c := NewClient(&ClientOptions{
		OnboardBaseURL: srv.URL,
		APIBaseURL:     srv.URL,
		AccessToken:    testJWT(t, time.Now().Add(10*time.Minute)),
	})
	if _, err := c.GetRankings(context.Background(), "u-1", "RES"); err != nil {
		t.Fatalf("GetRankings: %v", err)
	}
	if rawQuery != "user=u-1&category=RES" {
		t.Fatalf("unexpected query order: %q", rawQuery)
	}
}
