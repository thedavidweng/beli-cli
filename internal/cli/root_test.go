package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thedavidweng/beli-cli/internal/auth"
)

func TestRootJSONEnvelope(t *testing.T) {
	var out, errOut bytes.Buffer
	cmd := NewRootCmd("0.1.0", &out, &errOut)
	cmd.SetArgs([]string{"--json", "--pretty"})
	if code := ExecuteCmd(cmd); code != 0 {
		t.Fatalf("expected exit 0, got %d (%s)", code, errOut.String())
	}
	var env struct {
		OK   bool `json:"ok"`
		Meta struct {
			Command       string `json:"command"`
			SchemaVersion string `json:"schema_version"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("invalid json: %v (%s)", err, out.String())
	}
	if !env.OK || env.Meta.SchemaVersion == "" {
		t.Fatalf("unexpected envelope: %+v", env)
	}
}

func TestAuthStatusUnauthenticated(t *testing.T) {
	var out, errOut bytes.Buffer
	sessPath := filepath.Join(t.TempDir(), "session.json")
	cmd := NewRootCmd("0.1.0", &out, &errOut)
	cmd.SetArgs([]string{"--json", "--session-file", sessPath, "auth", "status"})
	if code := ExecuteCmd(cmd); code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(out.String(), `"authenticated":false`) {
		t.Fatalf("expected unauthenticated status, got: %s", out.String())
	}
}

func TestSafetyGatesOnMutationCommands(t *testing.T) {
	sessPath := filepath.Join(t.TempDir(), "session.json")
	store := auth.NewStore(sessPath)
	if err := store.Save(&auth.Session{UserID: "u-1", Username: "tester", AccessToken: "a", RefreshToken: "r"}); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	cmd := NewRootCmd("0.1.0", &out, &errOut)
	cmd.SetArgs([]string{"--json", "--read-only", "--session-file", sessPath, "bookmarks", "add", "123"})
	if code := ExecuteCmd(cmd); code != 4 {
		t.Fatalf("expected exit code 4 (READ_ONLY_VIOLATION), got %d (%s)", code, out.String())
	}

	out.Reset()
	errOut.Reset()
	cmd = NewRootCmd("0.1.0", &out, &errOut)
	cmd.SetArgs([]string{"--json", "--session-file", sessPath, "bookmarks", "add", "123"})
	if code := ExecuteCmd(cmd); code != 10 {
		t.Fatalf("expected exit code 10 (CONFIRMATION_REQUIRED), got %d (%s)", code, out.String())
	}

	out.Reset()
	errOut.Reset()
	cmd = NewRootCmd("0.1.0", &out, &errOut)
	cmd.SetArgs([]string{"--json", "--dry-run", "--session-file", sessPath, "bookmarks", "add", "123"})
	if code := ExecuteCmd(cmd); code != 0 {
		t.Fatalf("expected exit code 0 on dry-run, got %d (%s)", code, out.String())
	}
	if !strings.Contains(out.String(), `"planned_mutations"`) {
		t.Fatalf("expected planned_mutations in dry-run output: %s", out.String())
	}
}
