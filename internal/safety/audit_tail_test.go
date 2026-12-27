package safety

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// referenceReadAudit is a straightforward forward scan matching the original
// ReadAudit semantics, used as the correctness oracle for the tail reader.
func referenceReadAudit(path string, limit int) ([]AuditEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var all []AuditEntry
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var e AuditEntry
		if err := json.Unmarshal([]byte(line), &e); err == nil {
			all = append(all, e)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if limit > 0 && len(all) > limit {
		all = all[len(all)-limit:]
	}
	return all, nil
}

func writeLines(tb testing.TB, lines []string) string {
	tb.Helper()
	path := filepath.Join(tb.TempDir(), "audit.jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		tb.Fatal(err)
	}
	for _, l := range lines {
		if _, err := f.WriteString(l); err != nil {
			tb.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		tb.Fatal(err)
	}
	return path
}

func validLine(i int) string {
	return fmt.Sprintf(`{"timestamp":"2026-01-01T00:00:00Z","command":"c%d","action":"a","target":"t%d","status":"ok"}`, i, i) + "\n"
}

func checkTailMatchesReference(tb testing.TB, path string, limit int) {
	tb.Helper()
	got, err := ReadAudit(path, limit)
	if err != nil {
		tb.Fatalf("ReadAudit: %v", err)
	}
	want, err := referenceReadAudit(path, limit)
	if err != nil {
		tb.Fatalf("reference: %v", err)
	}
	if len(got) != len(want) {
		tb.Fatalf("entry count mismatch: got %d want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			tb.Fatalf("entry %d mismatch: got %+v want %+v", i, got[i], want[i])
		}
	}
}

func TestReadAuditTailBasic(t *testing.T) {
	lines := make([]string, 0, 200)
	for i := 0; i < 200; i++ {
		lines = append(lines, validLine(i))
	}
	path := writeLines(t, lines)
	for _, limit := range []int{1, 5, 50, 200, 500} {
		checkTailMatchesReference(t, path, limit)
	}
}

func TestReadAuditTailSkipsMalformed(t *testing.T) {
	lines := []string{}
	for i := 0; i < 20; i++ {
		lines = append(lines, validLine(i))
		if i%3 == 0 {
			lines = append(lines, "not json at all\n")
		}
		if i%4 == 0 {
			lines = append(lines, `{"broken":`+"\n")
		}
	}
	// malformed trailing lines must not shadow older valid entries
	lines = append(lines, "garbage\n", "{}\n") // {} is valid JSON and a valid (empty) entry
	path := writeLines(t, lines)
	checkTailMatchesReference(t, path, 7)
}

func TestReadAuditTailLongLinesAcrossChunks(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	lines := make([]string, 0, 300)
	for i := 0; i < 300; i++ {
		pad := strings.Repeat("x", rng.Intn(2000))
		lines = append(lines, fmt.Sprintf(`{"timestamp":"2026-01-01T00:00:00Z","command":"c%d","action":"a","target":%q,"status":"ok"}`, i, pad)+"\n")
	}
	path := writeLines(t, lines)
	checkTailMatchesReference(t, path, 50)
}

func TestReadAuditTailNoTrailingNewline(t *testing.T) {
	lines := []string{validLine(0), validLine(1)}
	// last line without trailing newline
	lines[len(lines)-1] = strings.TrimSuffix(lines[len(lines)-1], "\n")
	path := writeLines(t, lines)
	got, err := ReadAudit(path, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].Command != "c1" {
		t.Fatalf("unexpected entries: %+v", got)
	}
}

func TestReadAuditTailEmptyAndMissing(t *testing.T) {
	path := writeLines(t, nil)
	got, err := ReadAudit(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("expected no entries, got %+v", got)
	}
	missing, err := ReadAudit(filepath.Join(t.TempDir(), "nope.jsonl"), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 0 {
		t.Fatalf("expected no entries for missing file, got %+v", missing)
	}
}

func TestReadAuditTailEmptyFileMatchesForwardScanTypes(t *testing.T) {
	path := writeLines(t, nil)
	got, err := ReadAudit(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("expected nil slice for empty existing file (JSON null), got %#v", got)
	}
	// malformed-only file is also empty of valid entries
	path = writeLines(t, []string{"garbage\n", "{broken\n"})
	got, err = ReadAudit(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("expected nil slice for malformed-only file, got %#v", got)
	}
	// missing file keeps the pre-existing non-nil empty slice behavior
	missing, err := ReadAudit(filepath.Join(t.TempDir(), "nope.jsonl"), 10)
	if err != nil {
		t.Fatal(err)
	}
	if missing == nil {
		t.Fatal("expected non-nil empty slice for missing file")
	}
}

func TestReadAuditTailHugeLimitSmallFile(t *testing.T) {
	path := writeLines(t, []string{validLine(0)})
	got, err := ReadAudit(path, 1<<40)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(got))
	}
}

func TestReadAuditTailOldestToNewestOrder(t *testing.T) {
	lines := make([]string, 0, 100)
	for i := 0; i < 100; i++ {
		lines = append(lines, validLine(i))
	}
	path := writeLines(t, lines)
	got, err := ReadAudit(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range got {
		want := fmt.Sprintf("c%d", 90+i)
		if e.Command != want {
			t.Fatalf("entry %d: got command %q want %q", i, e.Command, want)
		}
	}
}

func TestReadAuditTailLineLargerThanChunk(t *testing.T) {
	pad := strings.Repeat("x", 70*1024)
	lines := []string{
		validLine(0),
		fmt.Sprintf(`{"timestamp":"2026-01-01T00:00:00Z","command":"long","action":"a","target":%q,"status":"ok"}`, pad) + "\n",
		validLine(2),
	}
	path := writeLines(t, lines)
	checkTailMatchesReference(t, path, 2)
	checkTailMatchesReference(t, path, 50)
}

func TestInitialAuditTailChunk(t *testing.T) {
	for limit := 1; limit <= 50; limit++ {
		if got := initialAuditTailChunk(limit); got != tailInitialChunkSize {
			t.Fatalf("limit %d: got initial chunk %d, want %d", limit, got, tailInitialChunkSize)
		}
	}
	prev := initialAuditTailChunk(51)
	if prev <= tailInitialChunkSize {
		t.Fatalf("limit 51: got initial chunk %d, want growth beyond %d", prev, tailInitialChunkSize)
	}
	for limit := 52; limit < 10000; limit++ {
		got := initialAuditTailChunk(limit)
		if got < prev {
			t.Fatalf("limit %d: chunk size regressed from %d to %d", limit, prev, got)
		}
		if got > tailChunkSize {
			t.Fatalf("limit %d: chunk size %d exceeds max %d", limit, got, tailChunkSize)
		}
		prev = got
	}
}
