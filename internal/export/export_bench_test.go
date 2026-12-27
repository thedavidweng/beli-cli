package export

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"testing"
	"time"

	"github.com/thedavidweng/beli-cli/internal/beli"
)

const (
	benchPlaces    = 240
	benchPhotos    = 4
	benchFetchWait = time.Millisecond
)

type benchSource struct {
	user     *beli.User
	scores   []beli.Score
	rankings map[string][]beli.Ranking
	photos   []beli.Photo
	notes    []beli.TextNote
	latency  time.Duration
}

func (s *benchSource) pause(ctx context.Context) error {
	if s.latency == 0 {
		return nil
	}
	t := time.NewTimer(s.latency)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (s *benchSource) GetLoggedIn(ctx context.Context) (*beli.User, error) {
	if err := s.pause(ctx); err != nil {
		return nil, err
	}
	return s.user, nil
}

func (s *benchSource) GetUserScores(ctx context.Context, _ string) ([]beli.Score, error) {
	if err := s.pause(ctx); err != nil {
		return nil, err
	}
	return s.scores, nil
}

func (s *benchSource) GetRankings(ctx context.Context, _, cat string) ([]beli.Ranking, error) {
	if err := s.pause(ctx); err != nil {
		return nil, err
	}
	return s.rankings[cat], nil
}

func (s *benchSource) GetBookmarks(ctx context.Context, _, _ string) ([]beli.Bookmark, error) {
	if err := s.pause(ctx); err != nil {
		return nil, err
	}
	return nil, nil
}

func (s *benchSource) GetUserPhotos(ctx context.Context, _ string) ([]beli.Photo, error) {
	if err := s.pause(ctx); err != nil {
		return nil, err
	}
	return s.photos, nil
}

func (s *benchSource) GetUserNotes(ctx context.Context, _, _ string) ([]beli.TextNote, error) {
	if err := s.pause(ctx); err != nil {
		return nil, err
	}
	return s.notes, nil
}

func (s *benchSource) DownloadFile(context.Context, string, string) (bool, error) { return true, nil }

type benchFixture struct {
	user       *beli.User
	scores     []beli.Score
	rankings   map[string][]beli.Ranking
	photos     []beli.Photo
	notes      []beli.TextNote
	labels     map[int][]string
	categories []string
}

func benchInputs() benchFixture {
	categories := []string{"BAK", "BAR", "COF", "DES", "RES"}
	user := &beli.User{ID: "u-bench", Username: "bench", FullName: "Bench User"}
	scores := make([]beli.Score, 0, benchPlaces)
	rankings := make(map[string][]beli.Ranking, len(categories))
	photos := make([]beli.Photo, 0, benchPlaces*benchPhotos)
	notes := make([]beli.TextNote, 0, benchPlaces)
	labels := make(map[int][]string, benchPlaces)
	score := 9.0
	for i := 0; i < benchPlaces; i++ {
		id := 1000 + i
		cat := categories[i%len(categories)]
		scores = append(scores, beli.Score{BusinessID: id, Category: cat, Value: score, Labels: []beli.Label{"bench"}})
		labels[id] = []string{"bench", "export"}
		rankings[cat] = append(rankings[cat], beli.Ranking{
			ID:       i + 1,
			Category: cat,
			Value:    score,
			Score:    &score,
			Business: beli.Business{
				ID:           id,
				PlaceID:      "place-" + strconv.Itoa(id),
				Name:         fmt.Sprintf("Bench Restaurant 美味 %03d", i),
				City:         "Vancouver",
				Neighborhood: "Mount Pleasant",
				Country:      "Canada",
				Lat:          49.26,
				Lng:          -123.10,
			},
			CreatedAt:       "2026-01-02T03:04:05Z",
			VisitDates:      []string{"2026-01-01", "2026-01-02"},
			LatestVisitDate: "2026-01-02",
		})
		notes = append(notes, beli.TextNote{ID: i + 1, Business: id, Value: "Excellent broth and crisp dumplings.", StartDT: "2026-01-02"})
		for j := 0; j < benchPhotos; j++ {
			photos = append(photos, beli.Photo{
				ID:           id*10 + j,
				Business:     id,
				Order:        j + 1,
				Status:       "ACTIVE",
				Image:        fmt.Sprintf("https://photos.example.test/%d/%d.jpg", id, j),
				Description:  "Seasonal dish",
				FavoriteDish: j == 0,
				CreatedAt:    "2026-01-02T03:04:05Z",
			})
		}
	}
	return benchFixture{user: user, scores: scores, rankings: rankings, photos: photos, notes: notes, labels: labels, categories: categories}
}

func flattenRankings(byCategory map[string][]beli.Ranking, categories []string) []beli.Ranking {
	out := make([]beli.Ranking, 0, benchPlaces)
	for _, cat := range categories {
		out = append(out, byCategory[cat]...)
	}
	return out
}

func benchmarkOptions() *Options {
	return &Options{Concurrency: 4, StarThresholds: DefaultStarThresholds()}
}

func BenchmarkAssemble(b *testing.B) {
	fx := benchInputs()
	rankings := flattenRankings(fx.rankings, fx.categories)
	opts := benchmarkOptions()
	b.ReportAllocs()
	for b.Loop() {
		ds := Assemble(fx.user, rankings, fx.labels, fx.photos, fx.notes, nil, fx.categories, opts)
		if len(ds.Places) != benchPlaces {
			b.Fatalf("assembled %d places", len(ds.Places))
		}
	}
}

func BenchmarkWriteOutputs(b *testing.B) {
	fx := benchInputs()
	rankings := flattenRankings(fx.rankings, fx.categories)
	ds := Assemble(fx.user, rankings, fx.labels, fx.photos, fx.notes, nil, fx.categories, benchmarkOptions())
	dir := b.TempDir()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := WriteOutputs(ds, dir); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSlugify(b *testing.B) {
	for _, tc := range []struct {
		name   string
		inputs []string
	}{
		{"ASCII", []string{"Bench Restaurant 123 Downtown Vancouver", "Cafe / Bistro! - A very long restaurant name with punctuation and spaces"}},
		{"MixedUnicode", []string{"Bench Restaurant 美味 123 Downtown Vancouver", "Café / Bistro! — A very long restaurant name with punctuation and spaces"}},
		{"Unicode", []string{"美味中餐厅火锅小酒馆特色菜品推荐测试名称美味中餐厅火锅小酒馆特色菜品推荐测试名称"}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for _, input := range tc.inputs {
					if Slugify(input) == "" {
						b.Fatal("empty slug")
					}
				}
			}
		})
	}
}

func BenchmarkRenderHelperHTML(b *testing.B) {
	fx := benchInputs()
	rankings := flattenRankings(fx.rankings, fx.categories)
	ds := Assemble(fx.user, rankings, fx.labels, fx.photos, fx.notes, nil, fx.categories, benchmarkOptions())
	dir := b.TempDir()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := WriteGoogleMapsHelperHTML(io.Discard, ds, dir); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBuildSuggestedReviewText(b *testing.B) {
	notes := "Excellent broth and crisp dumplings."
	withoutDescriptions := []PhotoExport{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}}
	withDescriptions := []PhotoExport{
		{ID: 1, Description: "Seasonal dish", FavoriteDish: true},
		{ID: 2, Description: "Crisp dumplings"},
		{ID: 3, Description: "Seasonal dish"},
		{ID: 4},
	}
	b.Run("NoDescriptions", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if BuildSuggestedReviewText(notes, withoutDescriptions) == "" {
				b.Fatal("empty review text")
			}
		}
	})
	b.Run("WithDescriptions", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if BuildSuggestedReviewText(notes, withDescriptions) == "" {
				b.Fatal("empty review text")
			}
		}
	})
}

func BenchmarkRunConcurrentFetch(b *testing.B) {
	fx := benchInputs()
	src := &benchSource{user: fx.user, scores: fx.scores, rankings: fx.rankings, photos: fx.photos, notes: fx.notes, latency: benchFetchWait}
	b.ReportAllocs()
	for b.Loop() {
		ds, err := Run(context.Background(), src, &Options{DryRun: true, IncludeBookmarks: true, Concurrency: 4, StarThresholds: DefaultStarThresholds()})
		if err != nil {
			b.Fatal(err)
		}
		if len(ds.Places) != benchPlaces {
			b.Fatalf("exported %d places", len(ds.Places))
		}
	}
}
