package export

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/thedavidweng/beli-cli/internal/beli"
)

type Options struct {
	OutputDir        string
	Categories       []string
	DownloadPhotos   bool
	IncludeBookmarks bool
	OnlyWithContent  bool
	Concurrency      int
	DryRun           bool
	StarThresholds   StarThresholds
	DataNeed         DataNeed
}

type Summary struct {
	TotalPlaces      int      `json:"total_places"`
	PlacesWithNotes  int      `json:"places_with_notes"`
	PlacesWithPhotos int      `json:"places_with_photos"`
	TotalPhotos      int      `json:"total_photos"`
	DownloadedPhotos int      `json:"downloaded_photos"`
	SkippedPhotos    int      `json:"skipped_photos"`
	FailedPhotos     int      `json:"failed_photos"`
	TotalBookmarks   int      `json:"total_bookmarks"`
	Categories       []string `json:"categories"`
}

type UserSummary struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	FullName string `json:"full_name"`
	HomeCity string `json:"home_city,omitempty"`
}

type PhotoExport struct {
	ID           int    `json:"id"`
	Order        int    `json:"order"`
	Description  string `json:"description,omitempty"`
	FavoriteDish bool   `json:"favorite_dish"`
	CreatedAt    string `json:"created_dt"`
	ImageURL     string `json:"image_url"`
	LocalPath    string `json:"local_path,omitempty"`
}

type PlaceExport struct {
	BusinessID               int           `json:"business_id"`
	PlaceID                  string        `json:"place_id,omitempty"`
	Name                     string        `json:"name"`
	Category                 string        `json:"category"`
	City                     string        `json:"city,omitempty"`
	Neighborhood             string        `json:"neighborhood,omitempty"`
	Country                  string        `json:"country,omitempty"`
	Lat                      float64       `json:"lat,omitempty"`
	Lng                      float64       `json:"lng,omitempty"`
	Price                    *int          `json:"price,omitempty"`
	Cuisines                 []string      `json:"cuisines,omitempty"`
	Website                  string        `json:"website,omitempty"`
	PhoneNumber              string        `json:"phone_number,omitempty"`
	Score                    float64       `json:"score"`
	Labels                   []string      `json:"labels,omitempty"`
	VisitDates               []string      `json:"visit_dates,omitempty"`
	LatestVisitDate          string        `json:"latest_visit_date,omitempty"`
	CreatedAt                string        `json:"created_dt,omitempty"`
	Notes                    string        `json:"notes,omitempty"`
	PhotoDir                 string        `json:"photo_dir,omitempty"`
	Photos                   []PhotoExport `json:"photos,omitempty"`
	GoogleMapsURL            string        `json:"google_maps_url"`
	GoogleMapsWriteReviewURL string        `json:"google_maps_write_review_url,omitempty"`
	SuggestedStars           int           `json:"suggested_stars"`
	SuggestedReviewText      string        `json:"suggested_review_text,omitempty"`
}

type Dataset struct {
	ExportedAt string          `json:"exported_at"`
	User       UserSummary     `json:"user"`
	Summary    Summary         `json:"summary"`
	Places     []PlaceExport   `json:"places"`
	Bookmarks  []beli.Bookmark `json:"bookmarks,omitempty"`
}

type BeliSource interface {
	GetLoggedIn(ctx context.Context) (*beli.User, error)
	GetUserScores(ctx context.Context, userID string) ([]beli.Score, error)
	GetRankings(ctx context.Context, userID, category string) ([]beli.Ranking, error)
	GetBookmarks(ctx context.Context, userID, category string) ([]beli.Bookmark, error)
	GetUserPhotos(ctx context.Context, userID string) ([]beli.Photo, error)
	GetUserNotes(ctx context.Context, userID, fieldName string) ([]beli.TextNote, error)
	DownloadFile(ctx context.Context, rawURL, dstPath string) (bool, error)
}

func Run(ctx context.Context, src BeliSource, opts *Options) (*Dataset, error) {
	var cfg Options
	if opts != nil {
		cfg = *opts
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 4
	}
	if cfg.Concurrency > 8 {
		cfg.Concurrency = 8
	}
	if cfg.StarThresholds == (StarThresholds{}) {
		cfg.StarThresholds = DefaultStarThresholds()
	}

	user, err := src.GetLoggedIn(ctx)
	if err != nil {
		return nil, fmt.Errorf("fetch profile: %w", err)
	}
	scores, err := src.GetUserScores(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("fetch user scores: %w", err)
	}

	labelsByBiz := make(map[int][]string, len(scores))
	catSet := make(map[string]struct{}, len(scores))
	for _, s := range scores {
		if s.Category != "" {
			catSet[s.Category] = struct{}{}
		}
		if len(s.Labels) > 0 {
			names := make([]string, 0, len(s.Labels))
			for _, lbl := range s.Labels {
				if name := strings.TrimSpace(string(lbl)); name != "" {
					names = append(names, name)
				}
			}
			if len(names) > 0 {
				labelsByBiz[s.BusinessID] = names
			}
		}
	}

	// plan stage
	categories := resolveCategories(cfg.Categories, catSet)
	plan := buildFetchPlan(categories, cfg.DataNeed, cfg.IncludeBookmarks)

	// fetch stage
	rankings, bookmarks, photos, notes, err := fetchExportData(ctx, src, user.ID, plan, cfg.Concurrency)
	if err != nil {
		return nil, err
	}

	// assemble stage
	if plan.Need&NeedLabels == 0 {
		labelsByBiz = nil
	}
	ds := Assemble(user, rankings, labelsByBiz, photos, notes, bookmarks, categories, &cfg)

	if cfg.DryRun {
		return ds, nil
	}

	if err := os.MkdirAll(cfg.OutputDir, 0o755); err != nil {
		return nil, fmt.Errorf("create output dir: %w", err)
	}

	if cfg.DownloadPhotos {
		downloadAllPhotos(ctx, src, ds, cfg.OutputDir, cfg.Concurrency)
	}

	if err := WriteOutputs(ds, cfg.OutputDir); err != nil {
		return nil, err
	}
	return ds, nil
}

type exportFetchKind uint8

const (
	fetchRankings exportFetchKind = iota
	fetchBookmarks
	fetchPhotos
	fetchNotes
)

type exportFetchJob struct {
	index         int
	categoryIndex int
	category      string
	kind          exportFetchKind
}

type exportFetchResult struct {
	job       exportFetchJob
	rankings  []beli.Ranking
	bookmarks []beli.Bookmark
	photos    []beli.Photo
	notes     []beli.TextNote
	err       error
}

func fetchExportData(ctx context.Context, src BeliSource, userID string, plan FetchPlan, concurrency int) ([]beli.Ranking, []beli.Bookmark, []beli.Photo, []beli.TextNote, error) {
	categories := plan.Categories
	jobs := make([]exportFetchJob, 0, len(categories)*2+2)
	for i, cat := range categories {
		jobs = append(jobs, exportFetchJob{categoryIndex: i, category: cat, kind: fetchRankings})
		if plan.wantBookmarks() {
			jobs = append(jobs, exportFetchJob{categoryIndex: i, category: cat, kind: fetchBookmarks})
		}
	}
	if plan.wantPhotos() {
		jobs = append(jobs, exportFetchJob{kind: fetchPhotos})
	}
	if plan.wantNotes() {
		jobs = append(jobs, exportFetchJob{kind: fetchNotes})
	}
	for i := range jobs {
		jobs[i].index = i
	}

	workerCount := min(concurrency, len(jobs))
	workerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	jobCh := make(chan exportFetchJob)
	resultCh := make(chan exportFetchResult, len(jobs))
	var firstErr error
	var errOnce sync.Once
	var wg sync.WaitGroup
	for range workerCount {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobCh {
				res := exportFetchResult{job: job}
				switch job.kind {
				case fetchRankings:
					res.rankings, res.err = src.GetRankings(workerCtx, userID, job.category)
					if res.err != nil {
						res.err = fmt.Errorf("fetch rankings for %s: %w", job.category, res.err)
					}
				case fetchBookmarks:
					res.bookmarks, res.err = src.GetBookmarks(workerCtx, userID, job.category)
					if res.err != nil {
						res.err = fmt.Errorf("fetch bookmarks for %s: %w", job.category, res.err)
					}
				case fetchPhotos:
					res.photos, res.err = src.GetUserPhotos(workerCtx, userID)
					if res.err != nil {
						res.err = fmt.Errorf("fetch photos: %w", res.err)
					}
				case fetchNotes:
					res.notes, res.err = src.GetUserNotes(workerCtx, userID, "NOTES")
					if res.err != nil {
						res.err = fmt.Errorf("fetch notes: %w", res.err)
					}
				}
				if res.err != nil {
					errOnce.Do(func() {
						firstErr = res.err
						cancel()
					})
				}
				resultCh <- res
			}
		}()
	}
feedJobs:
	for _, job := range jobs {
		select {
		case <-workerCtx.Done():
			break feedJobs
		case jobCh <- job:
		}
	}
	close(jobCh)
	wg.Wait()
	close(resultCh)

	rankingsByCat := make([][]beli.Ranking, len(categories))
	bookmarksByCat := make([][]beli.Bookmark, len(categories))
	var photos []beli.Photo
	var notes []beli.TextNote
	for res := range resultCh {
		if res.err != nil {
			continue
		}
		switch res.job.kind {
		case fetchRankings:
			rankingsByCat[res.job.categoryIndex] = res.rankings
		case fetchBookmarks:
			bookmarksByCat[res.job.categoryIndex] = res.bookmarks
		case fetchPhotos:
			photos = res.photos
		case fetchNotes:
			notes = res.notes
		}
	}
	if firstErr != nil {
		return nil, nil, nil, nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, nil, nil, err
	}

	totalRankings := 0
	totalBookmarks := 0
	for i := range categories {
		totalRankings += len(rankingsByCat[i])
		totalBookmarks += len(bookmarksByCat[i])
	}
	rankings := make([]beli.Ranking, 0, totalRankings)
	bookmarks := make([]beli.Bookmark, 0, totalBookmarks)
	for i := range categories {
		rankings = append(rankings, rankingsByCat[i]...)
		bookmarks = append(bookmarks, bookmarksByCat[i]...)
	}
	return rankings, bookmarks, photos, notes, nil
}

type photoJob struct {
	url     string
	dstPath string
}

func downloadAllPhotos(ctx context.Context, src BeliSource, ds *Dataset, outputDir string, concurrency int) {
	jobs := make(chan photoJob)
	var downloaded, skipped, failed atomic.Int64

	var wg sync.WaitGroup
	for range concurrency {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				ok, err := src.DownloadFile(ctx, job.url, job.dstPath)
				if err != nil {
					failed.Add(1)
					continue
				}
				if ok {
					downloaded.Add(1)
				} else {
					skipped.Add(1)
				}
			}
		}()
	}

	for i := range ds.Places {
		for j := range ds.Places[i].Photos {
			p := &ds.Places[i].Photos[j]
			if p.ImageURL == "" || p.LocalPath == "" {
				continue
			}
			select {
			case <-ctx.Done():
			case jobs <- photoJob{
				url:     p.ImageURL,
				dstPath: filepath.Join(outputDir, filepath.FromSlash(p.LocalPath)),
			}:
			}
		}
	}
	close(jobs)
	wg.Wait()

	ds.Summary.DownloadedPhotos = int(downloaded.Load())
	ds.Summary.SkippedPhotos = int(skipped.Load())
	ds.Summary.FailedPhotos = int(failed.Load())
}
