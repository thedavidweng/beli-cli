package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thedavidweng/beli-cli/internal/auth"
	"github.com/thedavidweng/beli-cli/internal/export"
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

func TestGMapsUploadPhotosSafetyGatesAndDryRun(t *testing.T) {
	dir := t.TempDir()
	ds := export.Dataset{
		ExportedAt: "2026-01-01T00:00:00Z",
		User:       export.UserSummary{Username: "tester"},
		Places: []export.PlaceExport{
			{BusinessID: 1, Name: "Photo Only", Category: "RES", PhotoDir: "photos/p-1", Photos: []export.PhotoExport{{ID: 10}}, GoogleMapsURL: "https://example.com/1"},
			{BusinessID: 2, Name: "Has Notes", Category: "RES", Notes: "Great spot", PhotoDir: "photos/p-2", Photos: []export.PhotoExport{{ID: 20}}, GoogleMapsURL: "https://example.com/2"},
		},
	}
	raw, err := json.Marshal(ds)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "export.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	cmd := NewRootCmd("0.1.0", &out, &errOut)
	cmd.SetArgs([]string{"--json", "--read-only", "gmaps", "upload-photos", "--dir", dir})
	if code := ExecuteCmd(cmd); code != 4 {
		t.Fatalf("expected exit 4 for --read-only, got %d (%s)", code, out.String())
	}

	out.Reset()
	cmd = NewRootCmd("0.1.0", &out, &errOut)
	cmd.SetArgs([]string{"--json", "gmaps", "upload-photos", "--dir", dir})
	if code := ExecuteCmd(cmd); code != 10 {
		t.Fatalf("expected exit 10 without --confirm, got %d (%s)", code, out.String())
	}

	out.Reset()
	cmd = NewRootCmd("0.1.0", &out, &errOut)
	cmd.SetArgs([]string{"--json", "--dry-run", "gmaps", "upload-photos", "--dir", dir})
	if code := ExecuteCmd(cmd); code != 0 {
		t.Fatalf("expected exit 0 on --dry-run, got %d (%s)", code, errOut.String())
	}
	got := out.String()
	if !strings.Contains(got, `"experimental":true`) || !strings.Contains(got, `"queued":1`) || !strings.Contains(got, `1:Photo Only`) {
		t.Fatalf("unexpected dry-run json: %s", got)
	}
	if strings.Contains(got, `"Has Notes"`) {
		t.Fatalf("expected written-review place skipped by default --photos-only=true: %s", got)
	}
}
