package export

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

const outputBufferSize = 64 * 1024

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
	bw := bufio.NewWriterSize(f, outputBufferSize)
	enc := json.NewEncoder(bw)
	enc.SetIndent("", "  ")
	if err := enc.Encode(ds); err != nil {
		_ = f.Close()
		return fmt.Errorf("marshal export.json: %w", err)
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

func writeCSV(filePath string, places []PlaceExport) error {
	f, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("open reviews.csv: %w", err)
	}
	bw := bufio.NewWriterSize(f, outputBufferSize)
	w := csv.NewWriter(bw)
	header := [15]string{
		"business_id", "name", "category", "city", "country", "place_id",
		"beli_score", "suggested_stars", "latest_visit_date", "notes",
		"photo_count", "photo_dir", "suggested_review_text", "google_maps_url", "google_maps_write_review_url",
	}
	if err := w.Write(header[:]); err != nil {
		_ = f.Close()
		return err
	}
	var row [15]string
	for i := range places {
		p := &places[i]
		row[0] = strconv.Itoa(p.BusinessID)
		row[1] = p.Name
		row[2] = p.Category
		row[3] = p.City
		row[4] = p.Country
		row[5] = p.PlaceID
		row[6] = strconv.FormatFloat(p.Score, 'f', 1, 64)
		row[7] = strconv.Itoa(p.SuggestedStars)
		row[8] = p.LatestVisitDate
		row[9] = p.Notes
		row[10] = strconv.Itoa(len(p.Photos))
		row[11] = p.PhotoDir
		row[12] = p.SuggestedReviewText
		row[13] = p.GoogleMapsURL
		row[14] = p.GoogleMapsWriteReviewURL
		if err := w.Write(row[:]); err != nil {
			_ = f.Close()
			return err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		_ = f.Close()
		return err
	}
	if err := bw.Flush(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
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
