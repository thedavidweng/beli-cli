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

func FilterQueue(ds *export.Dataset, done map[int]bool, opts QueueOptions) []*export.PlaceExport {
	capacity := len(ds.Places)
	if opts.Limit > 0 {
		capacity = min(capacity, opts.Limit)
	}
	queue := make([]*export.PlaceExport, 0, capacity)
	for i := range ds.Places {
		p := &ds.Places[i]
		if opts.BusinessID > 0 && p.BusinessID != opts.BusinessID {
			continue
		}
		if len(p.Photos) == 0 || blankString(p.PhotoDir) {
			continue
		}
		if opts.PhotosOnly && !blankString(p.Notes) {
			continue
		}
		if opts.Category != "" && !equalFold(p.Category, opts.Category) {
			continue
		}
		if opts.BusinessID == 0 && done[p.BusinessID] {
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
	return folderMatchesCached(got, want, "-"+strconv.Itoa(businessID), businessID)
}

func folderMatchesCached(got, want, idSuffix string, businessID int) bool {
	if got == want {
		return true
	}
	return businessID > 0 && strings.HasSuffix(got, idSuffix) && strings.HasSuffix(want, idSuffix)
}

func blankString(s string) bool {
	if s == "" {
		return true
	}
	if s[0]-33 < 95 && s[len(s)-1]-33 < 95 {
		return false
	}
	return blankStringSlow(s)
}

//go:noinline
func blankStringSlow(s string) bool {
	return strings.TrimSpace(s) == ""
}

//go:noinline
func equalFoldSlow(a, b string) bool {
	return strings.EqualFold(a, b)
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return equalFoldSlow(a, b)
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 0x80 || cb >= 0x80 {
			return equalFoldSlow(a, b)
		}
		if 'A' <= ca && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
