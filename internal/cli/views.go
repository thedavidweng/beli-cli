package cli

import (
	"bytes"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// tableView is a typed row projection: rows are appended cell by cell into a
// single TSV scratch buffer (integer cells via strconv.AppendInt, so the
// projection itself allocates nothing) and rendered with the exact column
// layout printTable's tabwriter (minwidth 0, tabwidth 2, padding 2,
// padchar ' ', no flags) produces for uniform rows — byte-identical, but
// without the per-line cell slices text/tabwriter allocates.
type tableView struct {
	header string
	tsv    bytes.Buffer
	nrows  int
	col    int
	maxcol int
}

func newTableView(header string, capacityHint int) *tableView {
	v := &tableView{header: header}
	v.tsv.Grow(capacityHint * 32)
	return v
}

func (v *tableView) cell(s string) {
	if v.col > 0 {
		v.tsv.WriteByte('\t')
	}
	v.tsv.WriteString(s)
	v.col++
}

func (v *tableView) cellInt(n int) {
	if v.col > 0 {
		v.tsv.WriteByte('\t')
	}
	var scratch [20]byte
	v.tsv.Write(strconv.AppendInt(scratch[:0], int64(n), 10))
	v.col++
}

func (v *tableView) endRow() {
	v.tsv.WriteByte('\n')
	if v.col > v.maxcol {
		v.maxcol = v.col
	}
	v.col = 0
	v.nrows++
}

// addRow is a convenience wrapper for small tables; hot paths should prefer
// the cell/cellInt/endRow projection, which allocates nothing per row.
func (v *tableView) addRow(cells ...string) {
	for _, c := range cells {
		v.cell(c)
	}
	v.endRow()
}

// columnWidths scans assembled TSV lines and returns the maximum rune width
// per column position. The slice covers every column position present in the
// input, including extra columns produced by tab characters embedded in cell
// content (which the projection never emits, but tolerates).
func columnWidths(tsv []byte, maxcol int) []int {
	widths := make([]int, 0, maxcol)
	for len(tsv) > 0 {
		nl := bytes.IndexByte(tsv, '\n')
		var line []byte
		if nl < 0 {
			line = tsv
			tsv = nil
		} else {
			line = tsv[:nl]
			tsv = tsv[nl+1:]
		}
		col := 0
		for {
			end := bytes.IndexByte(line, '\t')
			var cellB []byte
			if end < 0 {
				cellB = line
			} else {
				cellB = line[:end]
			}
			for len(widths) <= col {
				widths = append(widths, 0)
			}
			if w := utf8.RuneCount(cellB); w > widths[col] {
				widths[col] = w
			}
			col++
			if end < 0 {
				break
			}
			line = line[end+1:]
		}
	}
	return widths
}

// writeAlignedRows writes the TSV lines to out applying tabwriter-compatible
// padding: every column except each row's last is padded with spaces to the
// widest rune count in that column plus two spaces; the last cell is
// written as-is.
func writeAlignedRows(out *bytes.Buffer, tsv []byte, widths []int) {
	for len(tsv) > 0 {
		nl := bytes.IndexByte(tsv, '\n')
		var line []byte
		if nl < 0 {
			line = tsv
			tsv = nil
		} else {
			line = tsv[:nl]
			tsv = tsv[nl+1:]
		}
		col := 0
		for {
			end := bytes.IndexByte(line, '\t')
			last := end < 0
			var cellB []byte
			if last {
				cellB = line
			} else {
				cellB = line[:end]
			}
			out.Write(cellB)
			if last {
				break
			}
			pad := widths[col] - utf8.RuneCount(cellB) + 2
			for i := 0; i < pad; i++ {
				out.WriteByte(' ')
			}
			col++
			line = line[end+1:]
		}
		out.WriteByte('\n')
	}
}

func (v *tableView) writeTo(w io.Writer) error {
	var tsv bytes.Buffer
	if v.header != "" {
		tsv.WriteString(v.header)
		tsv.WriteByte('\n')
	}
	tsv.Write(v.tsv.Bytes())
	raw := tsv.Bytes()
	maxcol := v.maxcol
	if v.header != "" {
		if hc := strings.Count(v.header, "\t") + 1; hc > maxcol {
			maxcol = hc
		}
	}
	widths := columnWidths(raw, maxcol)
	var out bytes.Buffer
	out.Grow(len(raw) + len(raw)/4)
	writeAlignedRows(&out, raw, widths)
	_, err := w.Write(out.Bytes())
	return err
}

// lowerNeedle is a substring filter query pre-lowercased once, so callers
// filtering many rows do not repeat strings.ToLower on the needle.
type lowerNeedle string

func newLowerNeedle(query string) lowerNeedle {
	return lowerNeedle(strings.ToLower(strings.TrimSpace(query)))
}

func (n lowerNeedle) active() bool {
	return n != ""
}

func (n lowerNeedle) matches(haystack string) bool {
	return strings.Contains(strings.ToLower(haystack), string(n))
}
