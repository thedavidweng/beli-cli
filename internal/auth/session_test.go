package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func makeTestJWT(t *testing.T, userID string, exp time.Time) string {
	t.Helper()
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	body, err := json.Marshal(map[string]any{"user_id": userID, "exp": exp.Unix()})
	if err != nil {
		t.Fatal(err)
	}
	return hdr + "." + base64.RawURLEncoding.EncodeToString(body) + ".sig"
}

func TestStoreSaveLoadDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "beli", "session.json")
	store := NewStore(path)

	want := &Session{
		UserID:       "11111111-1111-1111-1111-111111111111",
		Username:     "example",
		AccessToken:  "access-tok",
		RefreshToken: "refresh-tok",
	}
	if err := store.Save(want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if runtime.GOOS != "windows" {
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Fatalf("expected 0600 permissions, got %o", mode)
		}
	}

	got, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.UserID != want.UserID || got.RefreshToken != want.RefreshToken {
		t.Fatalf("session mismatch: got %+v, want %+v", got, want)
	}

	if err := store.Delete(); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := store.Delete(); err != nil {
		t.Fatalf("second Delete should be idempotent, got: %v", err)
	}
}

func TestJWTClaimsAndExpiry(t *testing.T) {
	future := makeTestJWT(t, "uid-123", time.Now().Add(10*time.Minute))
	past := makeTestJWT(t, "uid-123", time.Now().Add(-1*time.Minute))

	uid, err := JWTUserID(future)
	if err != nil || uid != "uid-123" {
		t.Fatalf("JWTUserID: got (%q, %v)", uid, err)
	}
	if IsExpired(future, time.Minute) {
		t.Fatal("expected future token not to be expired")
	}
	if !IsExpired(past, time.Minute) {
		t.Fatal("expected past token to be expired")
	}
	if !IsExpired("not-a-jwt", time.Minute) {
		t.Fatal("expected malformed token to count as expired")
	}
}

func TestLoadFromBitwarden(t *testing.T) {
	orig := runBWCommand
	t.Cleanup(func() { runBWCommand = orig })

	var capturedSession string
	runBWCommand = func(_ context.Context, sessionKey string, _ ...string) ([]byte, error) {
		capturedSession = sessionKey
		return []byte(`{"id":"item-1","name":"beliapp.co","login":{"username":"user@example.com","password":"secret"}}`), nil
	}

	creds, err := LoadFromBitwarden(context.Background(), "beliapp.co", "sess-abc")
	if err != nil {
		t.Fatalf("LoadFromBitwarden: %v", err)
	}
	if capturedSession != "sess-abc" {
		t.Fatalf("expected session key passed to bw, got %q", capturedSession)
	}
	if creds.Username != "user@example.com" || creds.Password != "secret" {
		t.Fatalf("unexpected creds: %+v", creds)
	}
}
