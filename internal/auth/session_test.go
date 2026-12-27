package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func makeTestJWT(tb testing.TB, userID string, exp time.Time) string {
	tb.Helper()
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	body, err := json.Marshal(map[string]any{"user_id": userID, "exp": exp.Unix()})
	if err != nil {
		tb.Fatal(err)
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

func referenceParseJWTClaims(token string) (jwtClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return jwtClaims{}, os.ErrInvalid
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return jwtClaims{}, err
	}
	var claims jwtClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return jwtClaims{}, err
	}
	return claims, nil
}

func TestParseJWTClaimsMatchesEncodingJSON(t *testing.T) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payloads := []string{
		`{}`,
		` { "exp" : 123, "user_id" : "uid-123" } `,
		`{"exp":123,"user_id":"uid-123","unknown":[true,false,null,{"nested":"value"}]}`,
		`{"exp":1,"exp":2,"user_id":"first","user_id":"second"}`,
		`{"exp":5,"exp":null,"user_id":"keep","user_id":null}`,
		`{"exp":0,"user_id":""}`,
		`{"exp":-0}`,
		`{"exp":9223372036854775807}`,
		`{"exp":-9223372036854775808}`,
		`{"exp":1e3}`,
		`{"exp":1.0}`,
		`{"exp":9223372036854775808}`,
		`{"exp":-9223372036854775809}`,
		`{"exp":01}`,
		`{"exp":"123"}`,
		`{"user_id":123}`,
		`{"Exp":5}`,
		`{"USER_ID":"upper"}`,
		`{"\u0065xp":7}`,
		`{"user_id":"caf\u00e9"}`,
		`{"user_id":"emoji\ud83d\ude00"}`,
		`{"user_id":"lone\ud800"}`,
		`{"user_id":"slash\/ok"}`,
		`{"unknown":{"deep":[{"escaped":"\u0041"},"\n",1.25e2]}}`,
		`{"exp":1,"unknown":"` + strings.Repeat("x", 600) + `"}`,
		`{"exp":1,}`,
		`{"exp":1`,
		`{"unknown":[1,]}`,
		`{"unknown":"bad\q"}`,
		`{"unknown":"bad\ud800x"}`,
		`{"exp":1} trailing`,
		`null`,
		`[]`,
		`"str"`,
		`{"user_id":"` + string([]byte{0xff}) + `"}`,
	}
	for _, payload := range payloads {
		token := header + "." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".sig"
		got, gotErr := parseJWTClaims(token)
		want, wantErr := referenceParseJWTClaims(token)
		if (gotErr != nil) != (wantErr != nil) {
			t.Errorf("%s: error mismatch got %v want %v", payload, gotErr, wantErr)
			continue
		}
		if gotErr == nil && got != want {
			t.Errorf("%s: claims mismatch got %+v want %+v", payload, got, want)
		}
	}
	for _, token := range []string{"", "a", "a.b", "a.b.c.d", header + "..sig"} {
		if _, err := parseJWTClaims(token); err == nil {
			t.Errorf("expected %q to be rejected", token)
		}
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

var jwtExpiryBenchmarkSink time.Time

func BenchmarkJWTExpiry(b *testing.B) {
	token := makeTestJWT(b, "uid-123", time.Now().Add(10*time.Minute))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		exp, err := JWTExpiry(token)
		if err != nil {
			b.Fatal(err)
		}
		jwtExpiryBenchmarkSink = exp
	}
}
