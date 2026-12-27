package export

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/thedavidweng/beli-cli/internal/beli"
)

type fakeSource struct {
	user      *beli.User
	scores    []beli.Score
	rankings  map[string][]beli.Ranking
	photos    []beli.Photo
	notes     []beli.TextNote
	downloads int
}

func (f *fakeSource) GetLoggedIn(context.Context) (*beli.User, error) { return f.user, nil }
func (f *fakeSource) GetUserScores(context.Context, string) ([]beli.Score, error) {
	return f.scores, nil
}

func (f *fakeSource) GetRankings(_ context.Context, _, cat string) ([]beli.Ranking, error) {
	return f.rankings[cat], nil
}

func (f *fakeSource) GetBookmarks(context.Context, string, string) ([]beli.Bookmark, error) {
	return nil, nil
}

func (f *fakeSource) GetUserPhotos(context.Context, string) ([]beli.Photo, error) {
	return f.photos, nil
}

func (f *fakeSource) GetUserNotes(context.Context, string, string) ([]beli.TextNote, error) {
	return f.notes, nil
}

func (f *fakeSource) DownloadFile(_ context.Context, _, dstPath string) (bool, error) {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(dstPath, []byte("img"), 0o644); err != nil {
		return false, err
	}
	f.downloads++
	return true, nil
}

type concurrentSource struct {
	fakeSource
	active atomic.Int32
	peak   atomic.Int32
}

func (s *concurrentSource) track() func() {
	n := s.active.Add(1)
	for {
		old := s.peak.Load()
		if n <= old || s.peak.CompareAndSwap(old, n) {
			break
		}
	}
	return func() { s.active.Add(-1) }
}

func (s *concurrentSource) pause() {
	done := s.track()
	defer done()
	time.Sleep(10 * time.Millisecond)
}

func (s *concurrentSource) GetRankings(ctx context.Context, userID, cat string) ([]beli.Ranking, error) {
	s.pause()
	return s.fakeSource.GetRankings(ctx, userID, cat)
}

func (s *concurrentSource) GetBookmarks(_ context.Context, _, cat string) ([]beli.Bookmark, error) {
	s.pause()
	id := 1
	if cat == "RES" {
		id = 2
	}
	return []beli.Bookmark{{ID: id, Category: cat}}, nil
}

func (s *concurrentSource) GetUserPhotos(ctx context.Context, userID string) ([]beli.Photo, error) {
	s.pause()
	return s.fakeSource.GetUserPhotos(ctx, userID)
}

func (s *concurrentSource) GetUserNotes(ctx context.Context, userID, field string) ([]beli.TextNote, error) {
	s.pause()
	return s.fakeSource.GetUserNotes(ctx, userID, field)
}

type failFastSource struct {
	fakeSource
	canceled atomic.Int32
	boom     error
}

func (s *failFastSource) GetRankings(ctx context.Context, _, cat string) ([]beli.Ranking, error) {
	if cat != "BAK" {
		return nil, s.boom
	}
	select {
	case <-ctx.Done():
		s.canceled.Store(1)
		return nil, ctx.Err()
	case <-time.After(200 * time.Millisecond):
		return nil, nil
	}
}

func TestFetchExportDataCancelsSiblingRequests(t *testing.T) {
	boom := errors.New("boom")
	src := &failFastSource{boom: boom}
	_, _, _, _, err := fetchExportData(context.Background(), src, "u-1", FetchPlan{Categories: []string{"BAK", "RES"}, Need: NeedRankings}, 2)
	if !errors.Is(err, boom) {
		t.Fatalf("fetchExportData error = %v, want %v", err, boom)
	}
	if src.canceled.Load() != 1 {
		t.Fatal("sibling ranking fetch was not canceled")
	}
}

func TestRunFetchesConcurrentlyInDeterministicOrder(t *testing.T) {
	src := &concurrentSource{fakeSource: fakeSource{
		user: &beli.User{ID: "u-1", Username: "tester"},
		scores: []beli.Score{
			{BusinessID: 101, Category: "RES", Value: 9.0},
			{BusinessID: 102, Category: "BAK", Value: 8.0},
		},
		rankings: map[string][]beli.Ranking{
			"RES": {{ID: 1, Category: "RES", Value: 9.0, Business: beli.Business{ID: 101, Name: "Res"}}},
			"BAK": {{ID: 2, Category: "BAK", Value: 8.0, Business: beli.Business{ID: 102, Name: "Bakery"}}},
		},
	}}
	ds, err := Run(context.Background(), src, &Options{DryRun: true, IncludeBookmarks: true, Concurrency: 3})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if peak := src.peak.Load(); peak < 2 || peak > 3 {
		t.Fatalf("peak concurrent fetches = %d, want 2..3", peak)
	}
	if len(ds.Bookmarks) != 2 || ds.Bookmarks[0].ID != 1 || ds.Bookmarks[1].ID != 2 {
		t.Fatalf("bookmarks not in deterministic category order: %+v", ds.Bookmarks)
	}
}

func TestScoreToStarsAndReviewBuilder(t *testing.T) {
	th := DefaultStarThresholds()
	if got := ScoreToStars(9.2, th); got != 5 {
		t.Fatalf("9.2 -> %d, want 5", got)
	}
	if got := ScoreToStars(7.5, th); got != 4 {
		t.Fatalf("7.5 -> %d, want 4", got)
	}
	if got := ScoreToStars(2.1, th); got != 1 {
		t.Fatalf("2.1 -> %d, want 1", got)
	}

	txt := BuildSuggestedReviewText("Great broth.", []PhotoExport{
		{Description: "Tonkotsu Ramen", FavoriteDish: true},
		{Description: "Gyoza"},
	})
	if !strings.Contains(txt, "Great broth.") || !strings.Contains(txt, "Tonkotsu Ramen (favorite)") {
		t.Fatalf("unexpected review text: %q", txt)
	}
}

func TestRunExportCreatesAllArtifacts(t *testing.T) {
	s1 := 9.4
	ended := "2025-01-01T00:00:00Z"
	src := &fakeSource{
		user: &beli.User{ID: "u-1", Username: "tester", FullName: "Test User"},
		scores: []beli.Score{
			{BusinessID: 101, Category: "RES", Value: 9.4, Labels: []beli.Label{"Date Night"}},
		},
		rankings: map[string][]beli.Ranking{
			"RES": {
				{
					ID:       1,
					Category: "RES",
					Score:    &s1,
					Business: beli.Business{ID: 101, PlaceID: "ChIJabc123", Name: "Cafe / Bistro!", City: "Seattle", Country: "US"},
				},
			},
		},
		photos: []beli.Photo{
			{ID: 50, Business: 101, Order: 1, Status: "ACTIVE", Image: "https://photos2.beliapp.cloud/p1.jpg", Description: "Matcha", FavoriteDish: true},
			{ID: 51, Business: 101, Order: 2, Status: "DELETED", Image: "https://photos2.beliapp.cloud/p2.jpg"},
		},
		notes: []beli.TextNote{
			{ID: 1, Business: 101, Value: "Loved it", StartDT: "2026-01-02"},
			{ID: 2, Business: 101, Value: "Old note", EndDT: &ended, StartDT: "2025-01-01"},
		},
	}

	outDir := t.TempDir()
	ds, err := Run(context.Background(), src, &Options{
		OutputDir:      outDir,
		DownloadPhotos: true,
		Concurrency:    2,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if ds.Summary.TotalPlaces != 1 || ds.Summary.TotalPhotos != 1 || ds.Summary.DownloadedPhotos != 1 {
		t.Fatalf("unexpected summary: %+v", ds.Summary)
	}
	p := ds.Places[0]
	if p.Notes != "Loved it" {
		t.Fatalf("expected only active note, got %q", p.Notes)
	}
	wantPlaceURL := "https://www.google.com/maps/search/?api=1&query=Cafe+%2F+Bistro%21&query_place_id=ChIJabc123"
	if p.GoogleMapsURL != wantPlaceURL {
		t.Fatalf("unexpected place url: got %q, want %q", p.GoogleMapsURL, wantPlaceURL)
	}
	if p.GoogleMapsWriteReviewURL != "https://search.google.com/local/writereview?placeid=ChIJabc123" {
		t.Fatalf("unexpected write review url: %q", p.GoogleMapsWriteReviewURL)
	}

	for _, name := range []string{"export.json", "reviews.csv", "gmaps-helper.html"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}

	f, err := os.Open(filepath.Join(outDir, "reviews.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) != 2 {
		t.Fatalf("expected 2 csv rows, got %d (%v)", len(rows), err)
	}
}

func TestAssembleSortsAfterInPlaceCompaction(t *testing.T) {
	user := &beli.User{ID: "u-1", Username: "tester"}
	rankings := []beli.Ranking{
		{ID: 1, Category: "RES", Value: 7.0, Business: beli.Business{ID: 201, Name: "Zed"}},
		{ID: 2, Category: "RES", Value: 10.0, Business: beli.Business{ID: 202, Name: "Skipped"}},
		{ID: 3, Category: "RES", Value: 9.0, Business: beli.Business{ID: 203, Name: "Beta"}},
		{ID: 4, Category: "RES", Value: 9.0, Business: beli.Business{ID: 204, Name: "Alpha"}},
	}
	notes := []beli.TextNote{
		{ID: 1, Business: 201, Value: "note", StartDT: "2026-01-01"},
		{ID: 2, Business: 203, Value: "note", StartDT: "2026-01-01"},
		{ID: 3, Business: 204, Value: "note", StartDT: "2026-01-01"},
	}
	ds := Assemble(user, rankings, nil, nil, notes, nil, []string{"RES"}, &Options{OnlyWithContent: true, Concurrency: 3, StarThresholds: DefaultStarThresholds()})
	got := make([]int, len(ds.Places))
	for i := range ds.Places {
		got[i] = ds.Places[i].BusinessID
	}
	want := []int{204, 203, 201}
	if !slices.Equal(got, want) {
		t.Fatalf("place order = %v, want %v", got, want)
	}
}

func TestSlugifyASCIIAndUnicodeOutput(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{"Cafe / Bistro!", "cafe-bistro"},
		{"UPPER case--plus+++42", "upper-case-plus-42"},
		{"美味 Café", "美味-café"},
		{"", "place"},
		{"!!!", "place"},
	} {
		if got := Slugify(tc.input); got != tc.want {
			t.Errorf("Slugify(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestSlugifyPreservesUTF8Runes(t *testing.T) {
	longCJK := "Very Long Restaurant Name Downtown Vancouver 美味中餐厅火锅小酒馆特色菜品推荐测试名称"
	got := Slugify(longCJK)
	if !utf8.ValidString(got) {
		t.Fatalf("Slugify returned invalid UTF-8: %q", got)
	}
	if len([]rune(got)) > 64 {
		t.Fatalf("Slugify exceeded 64 runes: %d", len([]rune(got)))
	}
}

func TestWriteExportJSONMatchesEncoderFormat(t *testing.T) {
	ds := &Dataset{
		ExportedAt: "2026-01-01T00:00:00Z",
		User:       UserSummary{ID: "u-1", Username: "tester"},
		Places: []PlaceExport{
			{BusinessID: 101, Name: "Cafe", Category: "RES", Score: 9.4, SuggestedStars: 5},
		},
		Summary: Summary{TotalPlaces: 1, Categories: []string{"RES"}},
	}
	path := filepath.Join(t.TempDir(), "export.json")
	if err := writeExportJSON(path, ds); err != nil {
		t.Fatalf("writeExportJSON: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	enc := json.NewEncoder(&want)
	enc.SetIndent("", "  ")
	if err := enc.Encode(ds); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want.Bytes()) {
		t.Fatalf("export.json mismatch:\ngot  %q\nwant %q", got, want.Bytes())
	}
}

func TestWriteCSVMatchesEncodingCSV(t *testing.T) {
	places := []PlaceExport{
		{
			BusinessID: 101, PlaceID: "place,1", Name: `Cafe "A"`, Category: "RES", City: " Seattle", Country: "US",
			Score: 9.45, SuggestedStars: 5, LatestVisitDate: "2026-01-02", Notes: "line one\nline two",
			PhotoDir: `\.`, SuggestedReviewText: "comma, text", GoogleMapsURL: "https://example.test/?a=1&b=2", GoogleMapsWriteReviewURL: "https://example.test/review",
			Photos: []PhotoExport{{ID: 1}},
		},
	}
	path := filepath.Join(t.TempDir(), "reviews.csv")
	if err := writeCSV(path, places); err != nil {
		t.Fatalf("writeCSV: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	w := csv.NewWriter(&want)
	header := []string{
		"business_id", "name", "category", "city", "country", "place_id",
		"beli_score", "suggested_stars", "latest_visit_date", "notes",
		"photo_count", "photo_dir", "suggested_review_text", "google_maps_url", "google_maps_write_review_url",
	}
	if err := w.Write(header); err != nil {
		t.Fatal(err)
	}
	for i := range places {
		p := &places[i]
		if err := w.Write([]string{
			strconv.Itoa(p.BusinessID), p.Name, p.Category, p.City, p.Country, p.PlaceID,
			strconv.FormatFloat(p.Score, 'f', 1, 64), strconv.Itoa(p.SuggestedStars), p.LatestVisitDate, p.Notes,
			strconv.Itoa(len(p.Photos)), p.PhotoDir, p.SuggestedReviewText, p.GoogleMapsURL, p.GoogleMapsWriteReviewURL,
		}); err != nil {
			t.Fatal(err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want.Bytes()) {
		t.Fatalf("reviews.csv mismatch:\ngot  %q\nwant %q", got, want.Bytes())
	}
}

func TestProgressPersistenceAndHelperSeeding(t *testing.T) {
	dir := t.TempDir()
	if err := SaveProgress(dir, map[int]bool{202: true, 101: true, 303: false}); err != nil {
		t.Fatalf("SaveProgress: %v", err)
	}
	prog, err := LoadProgress(dir)
	if err != nil {
		t.Fatalf("LoadProgress: %v", err)
	}
	if len(prog.CompletedBusinessIDs) != 2 || prog.CompletedBusinessIDs[0] != 101 || prog.CompletedBusinessIDs[1] != 202 {
		t.Fatalf("unexpected progress IDs: %+v", prog.CompletedBusinessIDs)
	}

	ds := &Dataset{
		ExportedAt: "2026-01-01T00:00:00Z",
		User:       UserSummary{Username: "tester"},
		Places: []PlaceExport{
			{BusinessID: 101, Name: "Place A", Category: "RES", Score: 9.0, SuggestedStars: 5},
		},
	}
	if err := RenderHelperHTML(dir, ds); err != nil {
		t.Fatalf("RenderHelperHTML: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "gmaps-helper.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(raw)
	for _, want := range []string{`const SEED_DONE = [101,202];`, `<option value="pending" selected>Pending only</option>`, `id="importProgressBtn"`, `value="photos-only"`, `class="score tier-hi"`} {
		if !strings.Contains(html, want) {
			t.Fatalf("helper HTML missing %q", want)
		}
	}
}

func TestAssembleSkipsDeletedPhotosWithoutCorruptingURLs(t *testing.T) {
	user := &beli.User{ID: "u-1", Username: "tester"}
	rankings := []beli.Ranking{
		{ID: 1, Category: "RES", Value: 9.0, Business: beli.Business{ID: 101, Name: "Res"}},
	}
	photos := []beli.Photo{
		{ID: 1, Business: 101, Order: 1, Status: "DELETED", Image: "https://x/deleted-first.jpg"},
		{ID: 2, Business: 101, Order: 2, Status: "ACTIVE", Image: "https://x/active-a.jpg"},
		{ID: 3, Business: 101, Order: 3, Status: "", Image: "", BBImage: "https://x/active-b.jpg"},
	}
	ds := Assemble(user, rankings, nil, photos, nil, nil, []string{"RES"}, &Options{StarThresholds: DefaultStarThresholds()})
	if len(ds.Places) != 1 {
		t.Fatalf("places: %d", len(ds.Places))
	}
	got := ds.Places[0].Photos
	if len(got) != 2 {
		t.Fatalf("expected 2 active photos, got %d: %+v", len(got), got)
	}
	if got[0].ImageURL != "https://x/active-a.jpg" || got[1].ImageURL != "https://x/active-b.jpg" {
		t.Fatalf("photo URLs corrupted: %+v", got)
	}
}
