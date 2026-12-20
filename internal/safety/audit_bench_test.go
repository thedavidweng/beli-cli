package safety

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func writeAuditBenchFile(tb testing.TB, entries int) string {
	tb.Helper()
	path := filepath.Join(tb.TempDir(), "audit.jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		tb.Fatal(err)
	}
	for i := 0; i < entries; i++ {
		fmt.Fprintf(f, `{"timestamp":"2026-01-01T00:00:%02dZ","command":"bookmarks.add","action":"add_bookmark","target":"%d","status":"ok"}`, i%60, i)
		fmt.Fprintln(f)
	}
	if err := f.Close(); err != nil {
		tb.Fatal(err)
	}
	return path
}

func BenchmarkReadAuditTail100K(b *testing.B) {
	path := writeAuditBenchFile(b, 100000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entries, err := ReadAudit(path, 50)
		if err != nil {
			b.Fatal(err)
		}
		if len(entries) != 50 {
			b.Fatalf("expected 50 entries, got %d", len(entries))
		}
	}
}
