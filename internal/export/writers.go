package export

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

const (
	outputBufferSize    = 64 * 1024
	maxPooledBufferSize = 8 << 20
)

var bufioWriterPool = sync.Pool{
	New: func() any { return bufio.NewWriterSize(io.Discard, outputBufferSize) },
}

var bytesBufferPool = sync.Pool{
	New: func() any { return &bytes.Buffer{} },
}

func acquireBufioWriter(w io.Writer) *bufio.Writer {
	bw, ok := bufioWriterPool.Get().(*bufio.Writer)
	if !ok {
		bw = bufio.NewWriterSize(io.Discard, outputBufferSize)
	}
	bw.Reset(w)
	return bw
}

func releaseBufioWriter(bw *bufio.Writer) {
	bw.Reset(io.Discard)
	bufioWriterPool.Put(bw)
}

func acquireBytesBuffer() *bytes.Buffer {
	buf, ok := bytesBufferPool.Get().(*bytes.Buffer)
	if !ok {
		buf = &bytes.Buffer{}
	}
	buf.Reset()
	return buf
}

func releaseBytesBuffer(buf *bytes.Buffer) {
	if buf.Cap() > maxPooledBufferSize {
		return
	}
	buf.Reset()
	bytesBufferPool.Put(buf)
}

func WriteOutputs(ds *Dataset, outputDir string) error {
	// export.json is the primary output: write it first so a failure here
	// leaves any previous export untouched, then write the derived CSV and
	// helper page concurrently.
	if err := writeExportJSON(filepath.Join(outputDir, "export.json"), ds); err != nil {
		return err
	}
	errs := make([]error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		errs[0] = writeCSV(filepath.Join(outputDir, "reviews.csv"), ds.Places)
	}()
	go func() {
		defer wg.Done()
		errs[1] = RenderHelperHTML(outputDir, ds)
	}()
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func writeExportJSON(jsonPath string, ds *Dataset) error {
	f, err := os.OpenFile(jsonPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("open export.json: %w", err)
	}
	bw := acquireBufioWriter(f)
	defer releaseBufioWriter(bw)
	compact := acquireBytesBuffer()
	defer releaseBytesBuffer(compact)
	indented := acquireBytesBuffer()
	defer releaseBytesBuffer(indented)
	if err := json.NewEncoder(compact).Encode(ds); err != nil {
		_ = f.Close()
		return fmt.Errorf("marshal export.json: %w", err)
	}
	if err := json.Indent(indented, compact.Bytes(), "", "  "); err != nil {
		_ = f.Close()
		return fmt.Errorf("marshal export.json: %w", err)
	}
	if _, err := bw.Write(indented.Bytes()); err != nil {
		_ = f.Close()
		return fmt.Errorf("write export.json: %w", err)
	}
	if err := bw.Flush(); err != nil {
		_ = f.Close()
		return fmt.Errorf("write export.json: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("write export.json: %w", err)
	}
	return nil
}

const csvHeader = "business_id,name,category,city,country,place_id,beli_score,suggested_stars,latest_visit_date,notes,photo_count,photo_dir,suggested_review_text,google_maps_url,google_maps_write_review_url\n"

func writeCSV(filePath string, places []PlaceExport) error {
	f, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("open reviews.csv: %w", err)
	}
	bw := acquireBufioWriter(f)
	defer releaseBufioWriter(bw)
	if _, err := bw.WriteString(csvHeader); err != nil {
		_ = f.Close()
		return err
	}
	row := acquireBytesBuffer()
	defer releaseBytesBuffer(row)
	for i := range places {
		p := &places[i]
		row.Reset()
		appendCSVInt(row, p.BusinessID)
		row.WriteByte(',')
		appendCSVField(row, p.Name)
		row.WriteByte(',')
		appendCSVField(row, p.Category)
		row.WriteByte(',')
		appendCSVField(row, p.City)
		row.WriteByte(',')
		appendCSVField(row, p.Country)
		row.WriteByte(',')
		appendCSVField(row, p.PlaceID)
		row.WriteByte(',')
		appendCSVFloat1(row, p.Score)
		row.WriteByte(',')
		appendCSVInt(row, p.SuggestedStars)
		row.WriteByte(',')
		appendCSVField(row, p.LatestVisitDate)
		row.WriteByte(',')
		appendCSVField(row, p.Notes)
		row.WriteByte(',')
		appendCSVInt(row, len(p.Photos))
		row.WriteByte(',')
		appendCSVField(row, p.PhotoDir)
		row.WriteByte(',')
		appendCSVField(row, p.SuggestedReviewText)
		row.WriteByte(',')
		appendCSVField(row, p.GoogleMapsURL)
		row.WriteByte(',')
		appendCSVField(row, p.GoogleMapsWriteReviewURL)
		row.WriteByte('\n')
		if _, err := bw.Write(row.Bytes()); err != nil {
			_ = f.Close()
			return err
		}
	}
	if err := bw.Flush(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func appendCSVInt(buf *bytes.Buffer, n int) {
	var tmp [20]byte
	b := strconv.AppendInt(tmp[:0], int64(n), 10)
	for i := range b {
		buf.WriteByte(b[i])
	}
}

func appendCSVFloat1(buf *bytes.Buffer, f float64) {
	var tmp [64]byte
	b := strconv.AppendFloat(tmp[:0], f, 'f', 1, 64)
	for i := range b {
		buf.WriteByte(b[i])
	}
}

func appendCSVField(buf *bytes.Buffer, field string) {
	if !csvFieldNeedsQuotes(field) {
		buf.WriteString(field)
		return
	}
	buf.WriteByte('"')
	for field != "" {
		i := strings.IndexAny(field, "\"\r\n")
		if i < 0 {
			i = len(field)
		}
		buf.WriteString(field[:i])
		field = field[i:]
		if field == "" {
			break
		}
		switch field[0] {
		case '"':
			buf.WriteString(`""`)
		case '\r':
			buf.WriteByte('\r')
		case '\n':
			buf.WriteByte('\n')
		}
		field = field[1:]
	}
	buf.WriteByte('"')
}

func csvFieldNeedsQuotes(field string) bool {
	if field == "" {
		return false
	}
	if field == `\.` {
		return true
	}
	for i := 0; i < len(field); i++ {
		switch field[i] {
		case '\n', '\r', '"', ',':
			return true
		}
	}
	r1, _ := utf8.DecodeRuneInString(field)
	return unicode.IsSpace(r1)
}

func LoadDataset(exportDir string) (*Dataset, error) {
	data, err := os.ReadFile(filepath.Join(exportDir, "export.json"))
	if err != nil {
		return nil, fmt.Errorf("read export.json: %w", err)
	}
	var ds Dataset
	if err := json.Unmarshal(data, &ds); err != nil {
		return nil, fmt.Errorf("parse export.json: %w", err)
	}
	return &ds, nil
}
