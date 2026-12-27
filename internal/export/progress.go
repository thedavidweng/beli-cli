package export

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

type Progress struct {
	CompletedBusinessIDs []int `json:"completed_business_ids"`
}

func ProgressPath(exportDir string) string {
	return filepath.Join(exportDir, "gmaps-progress.json")
}

func LoadProgress(exportDir string) (*Progress, error) {
	path := ProgressPath(exportDir)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Progress{}, nil
		}
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var prog Progress
	if err := json.Unmarshal(data, &prog); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &prog, nil
}

func SaveProgress(exportDir string, done map[int]bool) error {
	ids := make([]int, 0, len(done))
	for id, ok := range done {
		if ok {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	raw, err := json.MarshalIndent(Progress{CompletedBusinessIDs: ids}, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal progress: %w", err)
	}
	return os.WriteFile(ProgressPath(exportDir), append(raw, '\n'), 0o644)
}

func RenderHelperHTML(exportDir string, ds *Dataset) error {
	htmlPath := filepath.Join(exportDir, "gmaps-helper.html")
	f, err := os.OpenFile(htmlPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("open gmaps-helper.html: %w", err)
	}
	bw := acquireBufioWriter(f)
	defer releaseBufioWriter(bw)
	if err := WriteGoogleMapsHelperHTML(bw, ds, exportDir); err != nil {
		_ = f.Close()
		return fmt.Errorf("render gmaps-helper.html: %w", err)
	}
	if err := bw.Flush(); err != nil {
		_ = f.Close()
		return fmt.Errorf("write gmaps-helper.html: %w", err)
	}
	return f.Close()
}
