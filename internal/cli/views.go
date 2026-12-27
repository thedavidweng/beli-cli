package cli

import (
	"bufio"
	"bytes"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// tableView stores rows as TSV while tracking tabwriter-compatible column
// widths as cells are appended. Rendering then needs only one output pass.
type tableView struct {
	tsv    bytes.Buffer
	widths []int
	col    int
}

func newTableView(header string, capacityHint int) *tableView {
	v := &tableView{}
	if header != "" {
		v.widths = make([]int, 0, strings.Count(header, "\t")+1)
	}
	v.tsv.Grow(capacityHint*32 + len(header) + 1)
	if header != "" {
		for {
			cell, rest, ok := strings.Cut(header, "\t")
			v.cell(cell)
			if !ok {
				break
			}
			header = rest
		}
		v.endRow()
	}
	return v
}

func (v *tableView) cell(s string) {
	if v.col > 0 {
		v.tsv.WriteByte('\t')
	}
	v.tsv.WriteString(s)
	if strings.IndexByte(s, '\t') < 0 {
		v.finishCell(cellWidth(s))
		return
	}
	for {
		end := strings.IndexByte(s, '\t')
		if end < 0 {
			v.finishCell(cellWidth(s))
			return
		}
		v.finishCell(cellWidth(s[:end]))
		s = s[end+1:]
	}
}

func (v *tableView) finishCell(width int) {
	if v.col == len(v.widths) {
		v.widths = append(v.widths, width)
	} else if width > v.widths[v.col] {
		v.widths[v.col] = width
	}
	v.col++
}

func (v *tableView) cellInt(n int) {
	if v.col > 0 {
		v.tsv.WriteByte('\t')
	}
	var scratch [20]byte
	b := strconv.AppendInt(scratch[:0], int64(n), 10)
	v.tsv.Write(b)
	v.finishCell(len(b))
}

func (v *tableView) cellFloat1(n float64) {
	if v.col > 0 {
		v.tsv.WriteByte('\t')
	}
	var scratch [32]byte
	b := strconv.AppendFloat(scratch[:0], n, 'f', 1, 64)
	v.tsv.Write(b)
	v.finishCell(len(b))
}

func (v *tableView) cellBool(b bool) {
	if b {
		v.cell("true")
		return
	}
	v.cell("false")
}

func (v *tableView) endRow() {
	v.tsv.WriteByte('\n')
	v.col = 0
}

// addRow is a convenience wrapper for small tables; hot paths should prefer
// the cell/cellInt/endRow projection, which allocates nothing per row.
func (v *tableView) addRow(cells ...string) {
	for _, c := range cells {
		v.cell(c)
	}
	v.endRow()
}

func cellWidth(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return i + utf8.RuneCountInString(s[i:])
		}
	}
	return len(s)
}

func cellBytesWidth(b []byte) int {
	for i, c := range b {
		if c >= utf8.RuneSelf {
			return i + utf8.RuneCount(b[i:])
		}
	}
	return len(b)
}

const paddingSpaces = "                                                                "

func writePadding(out *bufio.Writer, n int) {
	for n >= len(paddingSpaces) {
		_, _ = out.WriteString(paddingSpaces)
		n -= len(paddingSpaces)
	}
	if n > 0 {
		_, _ = out.WriteString(paddingSpaces[:n])
	}
}

// writeAlignedRows writes TSV lines with tabwriter-compatible padding: every
// column except each row's last is padded to its widest rune count plus two.
func writeAlignedRows(out *bufio.Writer, tsv []byte, widths []int) {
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
			_, _ = out.Write(cellB)
			if last {
				break
			}
			width := 0
			if col < len(widths) {
				width = widths[col]
			}
			writePadding(out, width-cellBytesWidth(cellB)+2)
			col++
			line = line[end+1:]
		}
		_ = out.WriteByte('\n')
	}
}

func (v *tableView) writeTo(w io.Writer) error {
	raw := v.tsv.Bytes()
	if len(raw) == 0 {
		return nil
	}
	out := bufio.NewWriterSize(w, 32*1024)
	writeAlignedRows(out, raw, v.widths)
	return out.Flush()
}

// lowerNeedle is a substring filter query pre-lowercased once, so callers
// filtering many rows do not repeat strings.ToLower on the needle.
type lowerNeedle struct {
	needle string
	ascii  bool
}

func newLowerNeedle(query string) lowerNeedle {
	needle := strings.ToLower(strings.TrimSpace(query))
	return lowerNeedle{needle: needle, ascii: isASCII(needle)}
}

func (n lowerNeedle) active() bool {
	return n.needle != ""
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func asciiEqualFold(a, b byte) bool {
	if 'A' <= a && a <= 'Z' {
		a += 'a' - 'A'
	}
	if 'A' <= b && b <= 'Z' {
		b += 'a' - 'A'
	}
	return a == b
}

func (n lowerNeedle) matches(haystack string) bool {
	needle := n.needle
	if n.ascii && isASCII(haystack) {
		if len(needle) > len(haystack) {
			return false
		}
		for i := 0; i+len(needle) <= len(haystack); i++ {
			match := true
			for j := 0; j < len(needle); j++ {
				if !asciiEqualFold(haystack[i+j], needle[j]) {
					match = false
					break
				}
			}
			if match {
				return true
			}
		}
		return false
	}
	return strings.Contains(strings.ToLower(haystack), needle)
}
