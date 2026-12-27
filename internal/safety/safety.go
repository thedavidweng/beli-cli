package safety

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	clierr "github.com/thedavidweng/beli-cli/internal/errors"
)

type OperationTier string

const (
	TierRead        OperationTier = "read"
	TierMutation    OperationTier = "mutation"
	TierDestructive OperationTier = "destructive"
)

type PlannedMutation struct {
	Action  string `json:"action"`
	Target  string `json:"target"`
	Payload any    `json:"payload,omitempty"`
}

type Plan struct {
	DryRun           bool              `json:"dry_run"`
	PlannedMutations []PlannedMutation `json:"planned_mutations"`
}

func IsReadOnlyEnv() bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv("BELI_READONLY")))
	return v == "1" || v == "true" || v == "yes"
}

func Check(tier OperationTier, readOnly, dryRun, confirmed bool) *clierr.Error {
	if tier == TierRead {
		return nil
	}
	if readOnly || IsReadOnlyEnv() {
		return clierr.New(clierr.ReadOnlyViolation, "remote writes are blocked in read-only mode", clierr.CatSafety, false, nil)
	}
	if dryRun {
		return nil
	}
	if !confirmed {
		return clierr.New(clierr.ConfirmationRequired, fmt.Sprintf("this %s operation requires --confirm to execute (or pass --dry-run to preview)", tier), clierr.CatSafety, false, nil)
	}
	return nil
}

type AuditEntry struct {
	Timestamp string `json:"timestamp"`
	RequestID string `json:"request_id,omitempty"`
	Command   string `json:"command"`
	Action    string `json:"action"`
	Target    string `json:"target"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
}

func DefaultAuditPath() (string, error) {
	if env := strings.TrimSpace(os.Getenv("BELI_AUDIT_FILE")); env != "" {
		return env, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(dir, "beli", "audit.jsonl"), nil
}

func AppendAudit(path string, entry *AuditEntry) error {
	if path == "" || entry == nil {
		return nil
	}
	if entry.Timestamp == "" {
		entry.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		f, err = os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return err
		}
	}
	_, writeErr := f.Write(append(raw, '\n'))
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func ReadAudit(path string, limit int) ([]AuditEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []AuditEntry{}, nil
		}
		return nil, err
	}
	defer func() { _ = f.Close() }()

	if limit > 0 {
		return readAuditTail(f, limit)
	}

	var all []AuditEntry
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var e AuditEntry
		if err := json.Unmarshal(line, &e); err == nil {
			all = append(all, e)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return all, nil
}
