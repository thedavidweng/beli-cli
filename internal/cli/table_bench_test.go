package cli

import (
	"bytes"
	"fmt"
	"io"
	"math/rand"
	"strings"
	"testing"
	"text/tabwriter"
)

func BenchmarkPrintTable10K(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		view := newTableView("BIZ_ID\tCAT\tNAME\tCITY\tPLACE_ID", 10000)
		for j := 0; j < 10000; j++ {
			view.cellInt(j)
			view.cell("RES")
			view.cell("Some Restaurant Name")
			view.cell("Vancouver, BC")
			view.cell("ChIJplaceid0000000000")
			view.endRow()
		}
		if err := view.writeTo(io.Discard); err != nil {
			b.Fatal(err)
		}
	}
}

// printTableReference renders rows through the original closure-style
// printTable + text/tabwriter path, as the byte-identity oracle.
func printTableReference(header string, rows [][]string) string {
	var out bytes.Buffer
	tw := tabwriter.NewWriter(&out, 0, 2, 2, ' ', 0)
	if header != "" {
		_, _ = fmt.Fprintln(tw, header)
	}
	for _, row := range rows {
		_, _ = fmt.Fprintf(tw, "%s\n", strings.Join(row, "\t"))
	}
	if err := tw.Flush(); err != nil {
		panic(err)
	}
	return out.String()
}

func TestTableViewMatchesPrintTable(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	alphabet := []rune("abcXYZ 0192-éü漢字")
	randCell := func() string {
		n := rng.Intn(12)
		var sb strings.Builder
		for i := 0; i < n; i++ {
			sb.WriteRune(alphabet[rng.Intn(len(alphabet))])
		}
		return sb.String()
	}
	for trial := 0; trial < 200; trial++ {
		cols := 1 + rng.Intn(5)
		nRows := rng.Intn(30)
		headerCells := make([]string, cols)
		for c := range headerCells {
			headerCells[c] = randCell()
		}
		header := strings.Join(headerCells, "\t")
		rows := make([][]string, nRows)
		for r := range rows {
			row := make([]string, cols)
			for c := range row {
				row[c] = randCell()
			}
			rows[r] = row
		}
		view := newTableView(header, nRows)
		for _, row := range rows {
			view.addRow(row...)
		}
		var got bytes.Buffer
		if err := view.writeTo(&got); err != nil {
			t.Fatal(err)
		}
		want := printTableReference(header, rows)
		if got.String() != want {
			t.Fatalf("trial %d: mismatch\ngot:\n%q\nwant:\n%q", trial, got.String(), want)
		}
	}
}

func TestTableViewTypedCellsMatchPrintTable(t *testing.T) {
	view := newTableView("BIZ_ID\tSCORE\tFAV", 1)
	view.cellInt(-123)
	view.cellFloat1(8.5)
	view.cellBool(true)
	view.endRow()
	var got bytes.Buffer
	if err := view.writeTo(&got); err != nil {
		t.Fatal(err)
	}
	if want := printTableReference("BIZ_ID\tSCORE\tFAV", [][]string{{"-123", "8.5", "true"}}); got.String() != want {
		t.Fatalf("typed-cell mismatch: got %q want %q", got.String(), want)
	}
}

func TestTableViewEmbeddedNewlineMatchesPrintTable(t *testing.T) {
	header := "PHOTO_ID\tBIZ_ID\tFAV\tDESCRIPTION\tURL"
	rows := [][]string{{"1", "2", "false", "first\nsecond-long-description", "https://img"}}
	view := newTableView(header, len(rows))
	view.cellInt(1)
	view.cellInt(2)
	view.cellBool(false)
	view.cell(rows[0][3])
	view.cell(rows[0][4])
	view.endRow()
	var got bytes.Buffer
	if err := view.writeTo(&got); err != nil {
		t.Fatal(err)
	}
	if want := printTableReference(header, rows); got.String() != want {
		t.Fatalf("embedded-newline mismatch: got %q want %q", got.String(), want)
	}
}

func TestTableViewControlCellsMatchPrintTable(t *testing.T) {
	tests := []struct {
		name   string
		header string
		rows   [][]string
	}{
		{"unicode vertical tab", "H1\tH2", [][]string{{"ééé\v", "z"}, {"a", "b"}}},
		{"formfeed section", "H1\tH2", [][]string{{"éba\faaé", "z"}, {"a", "b"}}},
		{"single-cell flush", "H1\tH2", [][]string{{"aaaa", "b"}, {"x\ny", "z"}, {"c", "d"}}},
		{"embedded hard tab", "H1\tH2", [][]string{{"éé\twide", "z"}, {"a", "b"}}},
		{"irregular rows", "H1\tH2", [][]string{{"aaaa", "b"}, {"c"}, {"dd", "e"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			view := newTableView(tt.header, len(tt.rows))
			for _, row := range tt.rows {
				view.addRow(row...)
			}
			var got bytes.Buffer
			if err := view.writeTo(&got); err != nil {
				t.Fatal(err)
			}
			if want := printTableReference(tt.header, tt.rows); got.String() != want {
				t.Fatalf("control-cell mismatch: got %q want %q", got.String(), want)
			}
		})
	}
}

func TestTableViewEmptyAndNoHeader(t *testing.T) {
	view := newTableView("", 0)
	var out bytes.Buffer
	if err := view.writeTo(&out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "" {
		t.Fatalf("expected empty output, got %q", out.String())
	}
	// compare empty-row case against printTable oracle
	view = newTableView("A\tB", 0)
	out.Reset()
	if err := view.writeTo(&out); err != nil {
		t.Fatal(err)
	}
	if want := printTableReference("A\tB", nil); out.String() != want {
		t.Fatalf("header-only mismatch: got %q want %q", out.String(), want)
	}
}

func TestTableViewEmbeddedTabsDoNotPanic(t *testing.T) {
	view := newTableView("BIZ_ID\tDATE\tNOTE", 2)
	view.addRow("1", "2026-01-01", "note with\t\ttwo tabs")
	view.addRow("2", "2026-01-02", "plain")
	var out bytes.Buffer
	if err := view.writeTo(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "note with") {
		t.Fatalf("expected row content in output, got %q", out.String())
	}
}

func BenchmarkLowerNeedle10K(b *testing.B) {
	needle := newLowerNeedle("van")
	haystacks := [...]string{"Vancouver, BC", "Toronto, ON", "East Van", "Burnaby, BC"}
	b.ReportAllocs()
	for b.Loop() {
		matches := 0
		for i := 0; i < 10000; i++ {
			if needle.matches(haystacks[i%len(haystacks)]) {
				matches++
			}
		}
		if matches != 5000 {
			b.Fatalf("expected 5000 matches, got %d", matches)
		}
	}
}

func TestLowerNeedle(t *testing.T) {
	if newLowerNeedle("  ").active() {
		t.Fatal("blank needle should be inactive")
	}
	n := newLowerNeedle(" Van ")
	if !n.active() || !n.matches("East Vancouver") || n.matches("toronto") {
		t.Fatal("needle matching incorrect")
	}
	if !newLowerNeedle("é").matches("Café Émile") {
		t.Fatal("unicode needle matching incorrect")
	}
}
