package export

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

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
	catSet := make(map[string]struct{})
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

	categories := resolveCategories(cfg.Categories, catSet)

	var rankings []beli.Ranking
	var bookmarks []beli.Bookmark
	for _, cat := range categories {
		rk, err := src.GetRankings(ctx, user.ID, cat)
		if err != nil {
			return nil, fmt.Errorf("fetch rankings for %s: %w", cat, err)
		}
		rankings = append(rankings, rk...)

		if cfg.IncludeBookmarks {
			bm, err := src.GetBookmarks(ctx, user.ID, cat)
			if err != nil {
				return nil, fmt.Errorf("fetch bookmarks for %s: %w", cat, err)
			}
			bookmarks = append(bookmarks, bm...)
		}
	}

	photos, err := src.GetUserPhotos(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("fetch photos: %w", err)
	}
	notes, err := src.GetUserNotes(ctx, user.ID, "NOTES")
	if err != nil {
		return nil, fmt.Errorf("fetch notes: %w", err)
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

func resolveCategories(requested []string, discovered map[string]struct{}) []string {
	if len(requested) > 0 {
		out := make([]string, 0, len(requested))
		seen := make(map[string]struct{}, len(requested))
		for _, c := range requested {
			norm := strings.ToUpper(strings.TrimSpace(c))
			if norm == "" {
				continue
			}
			if _, ok := seen[norm]; !ok {
				seen[norm] = struct{}{}
				out = append(out, norm)
			}
		}
		sort.Strings(out)
		return out
	}
	out := make([]string, 0, len(discovered))
	for c := range discovered {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

func Assemble(
	user *beli.User,
	rankings []beli.Ranking,
	labelsByBiz map[int][]string,
	photos []beli.Photo,
	notes []beli.TextNote,
	bookmarks []beli.Bookmark,
	categories []string,
	opts *Options,
) *Dataset {
	notesByBiz := make(map[int][]beli.TextNote)
	for _, n := range notes {
		if n.EndDT != nil && strings.TrimSpace(*n.EndDT) != "" {
			continue
		}
		if strings.TrimSpace(n.Value) == "" {
			continue
		}
		notesByBiz[n.Business] = append(notesByBiz[n.Business], n)
	}

	photosByBiz := make(map[int][]beli.Photo)
	for i := range photos {
		p := &photos[i]
		if p.Status != "" && !strings.EqualFold(p.Status, "ACTIVE") {
			continue
		}
		if p.BestImageURL() == "" {
			continue
		}
		photosByBiz[p.Business] = append(photosByBiz[p.Business], *p)
	}

	places := make([]PlaceExport, 0, len(rankings))
	var placesWithNotes, placesWithPhotos, totalPhotos int

	for i := range rankings {
		r := &rankings[i]
		b := &r.Business
		score := r.Value
		if r.Score != nil {
			score = *r.Score
		}

		bizNotes := notesByBiz[b.ID]
		sort.Slice(bizNotes, func(i, j int) bool { return bizNotes[i].StartDT < bizNotes[j].StartDT })
		noteParts := make([]string, 0, len(bizNotes))
		for _, n := range bizNotes {
			noteParts = append(noteParts, strings.TrimSpace(n.Value))
		}
		joinedNotes := strings.Join(noteParts, "\n\n")

		bizPhotos := photosByBiz[b.ID]
		sort.Slice(bizPhotos, func(i, j int) bool {
			if bizPhotos[i].Order != bizPhotos[j].Order {
				return bizPhotos[i].Order < bizPhotos[j].Order
			}
			return bizPhotos[i].ID < bizPhotos[j].ID
		})

		if opts.OnlyWithContent && joinedNotes == "" && len(bizPhotos) == 0 {
			continue
		}

		dirSlug := fmt.Sprintf("%s-%d", Slugify(b.Name), b.ID)
		photoDir := ""
		exportedPhotos := make([]PhotoExport, 0, len(bizPhotos))
		if len(bizPhotos) > 0 {
			photoDir = path.Join("photos", dirSlug)
			for idx := range bizPhotos {
				p := &bizPhotos[idx]
				rawURL := p.BestImageURL()
				ext := photoExt(rawURL)
				relPath := path.Join(photoDir, fmt.Sprintf("%02d-%d%s", idx+1, p.ID, ext))
				exportedPhotos = append(exportedPhotos, PhotoExport{
					ID:           p.ID,
					Order:        p.Order,
					Description:  strings.TrimSpace(p.Description),
					FavoriteDish: bool(p.FavoriteDish),
					CreatedAt:    p.CreatedAt,
					ImageURL:     rawURL,
					LocalPath:    relPath,
				})
			}
		}

		if joinedNotes != "" {
			placesWithNotes++
		}
		if len(exportedPhotos) > 0 {
			placesWithPhotos++
			totalPhotos += len(exportedPhotos)
		}

		places = append(places, PlaceExport{
			BusinessID:               b.ID,
			PlaceID:                  b.PlaceID,
			Name:                     b.Name,
			Category:                 r.Category,
			City:                     b.City,
			Neighborhood:             b.Neighborhood,
			Country:                  b.Country,
			Lat:                      b.Lat,
			Lng:                      b.Lng,
			Price:                    b.Price,
			Cuisines:                 b.Cuisines,
			Website:                  b.Website,
			PhoneNumber:              b.PhoneNumber,
			Score:                    score,
			Labels:                   labelsByBiz[b.ID],
			VisitDates:               r.VisitDates,
			LatestVisitDate:          r.LatestVisitDate,
			CreatedAt:                r.CreatedAt,
			Notes:                    joinedNotes,
			PhotoDir:                 photoDir,
			Photos:                   exportedPhotos,
			GoogleMapsURL:            GoogleMapsPlaceURL(b.PlaceID, b.Lat, b.Lng, b.Name),
			GoogleMapsWriteReviewURL: GoogleMapsWriteReviewURL(b.PlaceID),
			SuggestedStars:           ScoreToStars(score, opts.StarThresholds),
			SuggestedReviewText:      BuildSuggestedReviewText(joinedNotes, exportedPhotos),
		})
	}

	sort.Slice(places, func(i, j int) bool {
		if places[i].Score != places[j].Score {
			return places[i].Score > places[j].Score
		}
		return places[i].Name < places[j].Name
	})

	homeCity := ""
	if user.HomeCity != nil {
		homeCity = *user.HomeCity
	}

	return &Dataset{
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		User: UserSummary{
			ID:       user.ID,
			Username: user.Username,
			FullName: user.FullName,
			HomeCity: homeCity,
		},
		Summary: Summary{
			TotalPlaces:      len(places),
			PlacesWithNotes:  placesWithNotes,
			PlacesWithPhotos: placesWithPhotos,
			TotalPhotos:      totalPhotos,
			TotalBookmarks:   len(bookmarks),
			Categories:       categories,
		},
		Places:    places,
		Bookmarks: bookmarks,
	}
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

func WriteOutputs(ds *Dataset, outputDir string) error {
	jsonPath := filepath.Join(outputDir, "export.json")
	raw, err := json.MarshalIndent(ds, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal export.json: %w", err)
	}
	if err := os.WriteFile(jsonPath, append(raw, '\n'), 0o644); err != nil {
		return fmt.Errorf("write export.json: %w", err)
	}

	if err := writeCSV(filepath.Join(outputDir, "reviews.csv"), ds.Places); err != nil {
		return err
	}

	htmlPath := filepath.Join(outputDir, "gmaps-helper.html")
	f, err := os.OpenFile(htmlPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("open gmaps-helper.html: %w", err)
	}
	if err := WriteGoogleMapsHelperHTML(f, ds, outputDir); err != nil {
		_ = f.Close()
		return fmt.Errorf("render gmaps-helper.html: %w", err)
	}
	return f.Close()
}

func writeCSV(filePath string, places []PlaceExport) error {
	f, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("open reviews.csv: %w", err)
	}
	w := csv.NewWriter(f)
	header := []string{
		"business_id", "name", "category", "city", "country", "place_id",
		"beli_score", "suggested_stars", "latest_visit_date", "notes",
		"photo_count", "photo_dir", "suggested_review_text", "google_maps_url", "google_maps_write_review_url",
	}
	if err := w.Write(header); err != nil {
		_ = f.Close()
		return err
	}
	for i := range places {
		p := &places[i]
		row := []string{
			strconv.Itoa(p.BusinessID),
			p.Name,
			p.Category,
			p.City,
			p.Country,
			p.PlaceID,
			strconv.FormatFloat(p.Score, 'f', 1, 64),
			strconv.Itoa(p.SuggestedStars),
			p.LatestVisitDate,
			p.Notes,
			strconv.Itoa(len(p.Photos)),
			p.PhotoDir,
			p.SuggestedReviewText,
			p.GoogleMapsURL,
			p.GoogleMapsWriteReviewURL,
		}
		if err := w.Write(row); err != nil {
			_ = f.Close()
			return err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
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

func Slugify(s string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "place"
	}
	if runes := []rune(out); len(runes) > 64 {
		out = strings.TrimRight(string(runes[:64]), "-")
	}
	return out
}

func photoExt(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ".jpg"
	}
	ext := strings.ToLower(path.Ext(u.Path))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".heic":
		return ext
	default:
		return ".jpg"
	}
}
