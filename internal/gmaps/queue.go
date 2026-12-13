package gmaps

import (
	"strconv"
	"strings"

	"github.com/thedavidweng/beli-cli/internal/export"
)

type PlaceStatus string

const (
	StatusUploaded PlaceStatus = "uploaded"
	StatusSkipped  PlaceStatus = "skipped"
	StatusFailed   PlaceStatus = "failed"
)

type QueueOptions struct {
	PhotosOnly bool
	Category   string
	BusinessID int
	Limit      int
}

type PlaceResult struct {
	BusinessID int         `json:"business_id"`
	Name       string      `json:"name"`
	Photos     int         `json:"photos"`
	Status     PlaceStatus `json:"status"`
	Detail     string      `json:"detail"`
	DurationMs int64       `json:"duration_ms"`
}

type UploadSummary struct {
	Browser  BrowserTarget `json:"browser"`
	Queued   int           `json:"queued"`
	Uploaded int           `json:"uploaded"`
	Skipped  int           `json:"skipped"`
	Failed   int           `json:"failed"`
	Photos   int           `json:"photos_uploaded"`
	Results  []PlaceResult `json:"results"`
}

func FilterQueue(ds *export.Dataset, done map[int]bool, opts QueueOptions) []export.PlaceExport {
	queue := make([]export.PlaceExport, 0, len(ds.Places))
	for i := range ds.Places {
		p := ds.Places[i]
		if opts.BusinessID > 0 && p.BusinessID != opts.BusinessID {
			continue
		}
		if opts.BusinessID == 0 && done[p.BusinessID] {
			continue
		}
		if len(p.Photos) == 0 || strings.TrimSpace(p.PhotoDir) == "" {
			continue
		}
		if opts.PhotosOnly && strings.TrimSpace(p.Notes) != "" {
			continue
		}
		if opts.Category != "" && !strings.EqualFold(p.Category, opts.Category) {
			continue
		}
		queue = append(queue, p)
		if opts.Limit > 0 && len(queue) >= opts.Limit {
			break
		}
	}
	return queue
}

func folderMatches(got, want string, businessID int) bool {
	if got == want {
		return true
	}
	suffix := "-" + strconv.Itoa(businessID)
	return businessID > 0 && strings.HasSuffix(got, suffix) && strings.HasSuffix(want, suffix)
}
