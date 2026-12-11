package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestRootJSONOutput(t *testing.T) {
	var out, errOut bytes.Buffer
	cmd := NewRootCmd("0.1.0", &out, &errOut)
	cmd.SetArgs([]string{"--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	var res map[string]string
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("invalid json: %v (%s)", err, out.String())
	}
	if res["name"] != "beli" || res["version"] != "0.1.0" {
		t.Fatalf("unexpected output: %+v", res)
	}
}

func TestAuthStatusUnauthenticated(t *testing.T) {
	var out, errOut bytes.Buffer
	sessPath := filepath.Join(t.TempDir(), "session.json")
	cmd := NewRootCmd("0.1.0", &out, &errOut)
	cmd.SetArgs([]string{"--json", "--session-file", sessPath, "auth", "status"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out.String(), `"authenticated": false`) {
		t.Fatalf("expected unauthenticated status, got: %s", out.String())
	}
}
