package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/thedavidweng/beli-cli/internal/beli"
)

const (
	rankingsBenchPlaces = 240
	rankingsBenchPhotos = 4
)

// rankingsBenchSource simulates the Beli API with per-endpoint latency
// weighted by payload size: the photos endpoint returns the user's full photo
// library (several URLs per photo) and notes the full note history, while
// per-category rankings pages are small.
type rankingsBenchSource struct {
	user     *beli.User
	scores   []beli.Score
	rankings map[string][]beli.Ranking
	photos   []beli.Photo
	notes    []beli.TextNote

	latencySmall time.Duration
	latencyNotes time.Duration
	latencyPhoto time.Duration

	notesCalls  atomic.Int32
	photosCalls atomic.Int32
}

func (s *rankingsBenchSource) pause(d time.Duration) {
	if d > 0 {
		time.Sleep(d)
	}
}

func (s *rankingsBenchSource) GetLoggedIn(context.Context) (*beli.User, error) {
	s.pause(s.latencySmall)
	return s.user, nil
}

func (s *rankingsBenchSource) GetUserScores(context.Context, string) ([]beli.Score, error) {
	s.pause(s.latencySmall)
	return s.scores, nil
}

func (s *rankingsBenchSource) GetRankings(_ context.Context, _, cat string) ([]beli.Ranking, error) {
	s.pause(s.latencySmall)
	return s.rankings[cat], nil
}

func (s *rankingsBenchSource) GetBookmarks(context.Context, string, string) ([]beli.Bookmark, error) {
	s.pause(s.latencySmall)
	return nil, nil
}

func (s *rankingsBenchSource) GetUserPhotos(context.Context, string) ([]beli.Photo, error) {
	s.photosCalls.Add(1)
	s.pause(s.latencyPhoto)
	return s.photos, nil
}

func (s *rankingsBenchSource) GetUserNotes(context.Context, string, string) ([]beli.TextNote, error) {
	s.notesCalls.Add(1)
	s.pause(s.latencyNotes)
	return s.notes, nil
}

func (s *rankingsBenchSource) DownloadFile(context.Context, string, string) (bool, error) {
	return true, nil
}

func rankingsBenchFixture() *rankingsBenchSource {
	categories := []string{"BAK", "BAR", "COF", "DES", "RES"}
	src := &rankingsBenchSource{
		user:         &beli.User{ID: "u-bench", Username: "bench", FullName: "Bench User"},
		rankings:     make(map[string][]beli.Ranking, len(categories)),
		latencySmall: time.Millisecond,
		latencyNotes: 2 * time.Millisecond,
		latencyPhoto: 5 * time.Millisecond,
	}
	score := 9.0
	for i := 0; i < rankingsBenchPlaces; i++ {
		id := 1000 + i
		cat := categories[i%len(categories)]
		src.scores = append(src.scores, beli.Score{BusinessID: id, Category: cat, Value: score})
		src.rankings[cat] = append(src.rankings[cat], beli.Ranking{
			ID:       i + 1,
			Category: cat,
			Value:    score,
			Score:    &score,
			Business: beli.Business{
				ID:      id,
				PlaceID: "place-" + strconv.Itoa(id),
				Name:    fmt.Sprintf("Bench Restaurant %03d", i),
				City:    "Vancouver",
				Country: "Canada",
			},
			LatestVisitDate: "2026-01-02",
		})
		src.notes = append(src.notes, beli.TextNote{ID: i + 1, Business: id, Value: "Bench note", StartDT: "2026-01-02"})
		for j := 0; j < rankingsBenchPhotos; j++ {
			src.photos = append(src.photos, beli.Photo{
				ID:       id*10 + j,
				Business: id,
				Order:    j + 1,
				Status:   "ACTIVE",
				Image:    fmt.Sprintf("https://photos.example.test/%d/%d.jpg", id, j),
			})
		}
	}
	return src
}

func BenchmarkRankingsTableRender10K(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		view := newTableView("BIZ_ID\tSCORE\tCAT\tNAME\tCITY\tPHOTOS\tNOTES\tPLACE_ID", 10000)
		for j := 0; j < 10000; j++ {
			view.cellInt(1000 + j)
			view.cellFloat1(8.7)
			view.cell("RES")
			view.cell("Bench Restaurant")
			view.cell("Vancouver")
			view.cellInt(4)
			view.cell("yes")
			view.cell("place-1000")
			view.endRow()
		}
		if err := view.writeTo(io.Discard); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkRankingsListCollect measures the wall-clock cost of collecting the
// data behind a default `rankings list` invocation (neither --has-notes nor
// --has-photos). On the base implementation this went through the full export
// pipeline including the photos and notes endpoints; the lightweight path
// must make zero notes/photos requests.
func BenchmarkRankingsListCollect(b *testing.B) {
	src := rankingsBenchFixture()
	b.ReportAllocs()
	for b.Loop() {
		src.notesCalls.Store(0)
		src.photosCalls.Store(0)
		ds, err := collectRankingsDataset(context.Background(), src, nil, false, false)
		if err != nil {
			b.Fatal(err)
		}
		if len(ds.Places) != rankingsBenchPlaces {
			b.Fatalf("collected %d places", len(ds.Places))
		}
		if n := src.notesCalls.Load(); n != 0 {
			b.Fatalf("notes endpoint called %d times on default listing", n)
		}
		if n := src.photosCalls.Load(); n != 0 {
			b.Fatalf("photos endpoint called %d times on default listing", n)
		}
	}
}
