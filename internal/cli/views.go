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
	tsv              bytes.Buffer
	widths           []int
	col              int
	rowCells         int
	expectedRowCells int
	hasRowShape      bool
	needsElastic     bool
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
	width, hasControl := scanCell(s)
	if hasControl {
		v.needsElastic = true
	}
	v.finishCell(width)
}

func (v *tableView) finishCell(width int) {
	if v.col == len(v.widths) {
		v.widths = append(v.widths, width)
	} else if width > v.widths[v.col] {
		v.widths[v.col] = width
	}
	v.col++
	v.rowCells++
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
	if !v.hasRowShape {
		v.expectedRowCells = v.rowCells
		v.hasRowShape = true
	} else if v.rowCells != v.expectedRowCells {
		v.needsElastic = true
	}
	v.rowCells = 0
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

func scanCell(s string) (width int, hasControl bool) {
	for i := 0; i < len(s); i++ {
		c := s[i]
		// Byte wraparound makes this one comparison for printable ASCII.
		if c-' ' < 96 {
			continue
		}
		if c >= utf8.RuneSelf {
			if strings.ContainsAny(s[i:], "\t\v\n\f") {
				hasControl = true
			}
			return i + utf8.RuneCountInString(s[i:]), hasControl
		}
		if c == '\t' || c == '\v' || c == '\n' || c == '\f' {
			hasControl = true
		}
	}
	return len(s), hasControl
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

type elasticCell struct {
	text  []byte
	width int
}

func parseElasticLines(raw []byte) [][]elasticCell {
	lines := [][]elasticCell{{}}
	start := 0
	for i, c := range raw {
		if c != '\t' && c != '\v' && c != '\n' && c != '\f' {
			continue
		}
		text := raw[start:i]
		last := len(lines) - 1
		lines[last] = append(lines[last], elasticCell{text: text, width: utf8.RuneCount(text)})
		if c == '\n' || c == '\f' {
			lines = append(lines, nil)
		}
		start = i + 1
	}
	if start < len(raw) {
		text := raw[start:]
		last := len(lines) - 1
		lines[last] = append(lines[last], elasticCell{text: text, width: utf8.RuneCount(text)})
	}
	return lines
}

func writeElasticSection(out *bufio.Writer, raw []byte) {
	lines := parseElasticLines(raw)
	widths := make([]int, 0, 8)
	var writeLines func(line0, line1 int)
	var format func(line0, line1 int)
	writeLines = func(line0, line1 int) {
		for i := line0; i < line1; i++ {
			for j, c := range lines[i] {
				_, _ = out.Write(c.text)
				if j < len(widths) {
					writePadding(out, widths[j]-c.width)
				}
			}
			if i+1 != len(lines) {
				_ = out.WriteByte('\n')
			}
		}
	}
	format = func(line0, line1 int) {
		column := len(widths)
		for this := line0; this < line1; this++ {
			line := lines[this]
			if column >= len(line)-1 {
				continue
			}
			writeLines(line0, this)
			line0 = this
			width := 0
			for ; this < line1; this++ {
				line = lines[this]
				if column >= len(line)-1 {
					break
				}
				if w := line[column].width + 2; w > width {
					width = w
				}
			}
			widths = append(widths, width)
			format(line0, this)
			widths = widths[:len(widths)-1]
			line0 = this
		}
		writeLines(line0, line1)
	}
	format(0, len(lines))
}

func writeElasticTabbed(out *bufio.Writer, raw []byte) {
	start := 0
	lineHasTab := false
	for i, c := range raw {
		switch c {
		case '\t', '\v':
			lineHasTab = true
		case '\n':
			if !lineHasTab {
				writeElasticSection(out, raw[start:i+1])
				start = i + 1
			}
			lineHasTab = false
		case '\f':
			writeElasticSection(out, raw[start:i+1])
			start = i + 1
			lineHasTab = false
		}
	}
	if start < len(raw) {
		writeElasticSection(out, raw[start:])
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
	if v.needsElastic {
		writeElasticTabbed(out, raw)
	} else {
		writeAlignedRows(out, raw, v.widths)
	}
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
