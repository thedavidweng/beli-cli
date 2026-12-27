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

func benchmarkReadAudit(b *testing.B, entries, limit int) {
	path := writeAuditBenchFile(b, entries)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		got, err := ReadAudit(path, limit)
		if err != nil {
			b.Fatal(err)
		}
		want := limit
		if want == 0 || want > entries {
			want = entries
		}
		if len(got) != want {
			b.Fatalf("expected %d entries, got %d", want, len(got))
		}
	}
}

func BenchmarkReadAuditTail100K(b *testing.B) {
	benchmarkReadAudit(b, 100000, 50)
}

func BenchmarkReadAuditTail50(b *testing.B) {
	benchmarkReadAudit(b, 100000, 50)
}

func BenchmarkReadAuditFull(b *testing.B) {
	benchmarkReadAudit(b, 100000, 0)
}
