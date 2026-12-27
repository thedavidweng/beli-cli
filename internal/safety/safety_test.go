package safety

import (
	"path/filepath"
	"testing"

	clierr "github.com/thedavidweng/beli-cli/internal/errors"
)

func TestSafetyCheckMatrix(t *testing.T) {
	if err := Check(TierRead, true, false, false); err != nil {
		t.Fatalf("read should always pass: %v", err)
	}
	if err := Check(TierMutation, true, false, true); err == nil || err.Code != clierr.ReadOnlyViolation {
		t.Fatalf("expected READ_ONLY_VIOLATION, got %v", err)
	}
	if err := Check(TierMutation, false, true, false); err != nil {
		t.Fatalf("dry-run should pass without confirm: %v", err)
	}
	if err := Check(TierDestructive, false, false, false); err == nil || err.Code != clierr.ConfirmationRequired {
		t.Fatalf("expected CONFIRMATION_REQUIRED, got %v", err)
	}
	if err := Check(TierDestructive, false, false, true); err != nil {
		t.Fatalf("confirmed write should pass: %v", err)
	}
}

func TestAuditAppendAndRead(t *testing.T) {
	p := filepath.Join(t.TempDir(), "audit.jsonl")
	if err := AppendAudit(p, &AuditEntry{Command: "bookmarks.add", Action: "add_bookmark", Target: "123", Status: "ok"}); err != nil {
		t.Fatal(err)
	}
	if err := AppendAudit(p, &AuditEntry{Command: "bookmarks.remove", Action: "remove_bookmark", Target: "123", Status: "ok"}); err != nil {
		t.Fatal(err)
	}
	got, err := ReadAudit(p, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Action != "remove_bookmark" {
		t.Fatalf("unexpected audit tail: %+v", got)
	}
}

func TestAuditAppendCreatesMissingDirectory(t *testing.T) {
	p := filepath.Join(t.TempDir(), "missing", "nested", "audit.jsonl")
	if err := AppendAudit(p, &AuditEntry{Command: "bookmarks.add", Action: "add_bookmark", Target: "123", Status: "ok"}); err != nil {
		t.Fatal(err)
	}
	got, err := ReadAudit(p, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Action != "add_bookmark" {
		t.Fatalf("unexpected audit entries: %+v", got)
	}
}
