package export

import (
	"bufio"
	"bytes"
	_ "embed"
	"html/template"
	"path/filepath"
	"strings"
	"testing"
)

//go:embed templates/gmaps_helper.html
var helperHTMLTemplateRef string

type templateHelperPlaceView struct {
	PlaceExport
	StarsOn        string
	StarsOff       string
	ScoreTier      string
	AbsPhotoDir    string
	HasNotes       bool
	HasPhotos      bool
	LocationString string
}

func templateHelperPlaces(ds *Dataset, outputAbs string) []templateHelperPlaceView {
	views := make([]templateHelperPlaceView, 0, len(ds.Places))
	for i := range ds.Places {
		p := ds.Places[i]
		absPhotoDir := ""
		if p.PhotoDir != "" {
			absPhotoDir = filepath.Join(outputAbs, filepath.FromSlash(p.PhotoDir))
		}
		locParts := make([]string, 0, 2)
		for _, s := range []string{p.Neighborhood, p.City} {
			if strings.TrimSpace(s) != "" {
				locParts = append(locParts, strings.TrimSpace(s))
			}
		}
		if strings.TrimSpace(p.City) == "" && strings.TrimSpace(p.Country) != "" {
			locParts = append(locParts, strings.TrimSpace(p.Country))
		}
		stars := min(max(p.SuggestedStars, 0), 5)
		views = append(views, templateHelperPlaceView{
			PlaceExport:    p,
			StarsOn:        starGlyphs[stars],
			StarsOff:       starGlyphs[5-stars],
			ScoreTier:      scoreTier(p.Score),
			AbsPhotoDir:    absPhotoDir,
			HasNotes:       strings.TrimSpace(p.Notes) != "",
			HasPhotos:      len(p.Photos) > 0,
			LocationString: strings.Join(locParts, " · "),
		})
	}
	return views
}

func renderStaticForTest(got *bytes.Buffer, ds *Dataset, data helperRenderData) error {
	bw := bufio.NewWriter(got)
	if err := renderHelperHTMLStatic(bw, ds, data); err != nil {
		return err
	}
	return bw.Flush()
}

// TestStaticHelperMatchesTemplate renders the same fixture through the
// original html/template pipeline and the static renderer and requires
// byte-identical output, locking in escaping and interactive behavior.
func TestStaticHelperMatchesTemplate(t *testing.T) {
	tmpl := template.Must(template.New("gmaps-helper").Funcs(template.FuncMap{"catLabel": categoryLabel}).Parse(helperHTMLTemplateRef))
	ds := &Dataset{
		ExportedAt: "2026-01-01T00:00:00Z",
		User:       UserSummary{Username: "tester"},
		Places: []PlaceExport{
			{
				BusinessID: 101, Name: "Place \"A\" & <Bistro> +\x00", Category: "RES", City: "Seattle", Country: "US", Neighborhood: "Capitol Hill",
				Score: 9.04, SuggestedStars: 5, LatestVisitDate: "2026-01-02", Notes: "n",
				GoogleMapsURL: "https://example.test/search?q=Café space+plus&x=%2f%zz<>", GoogleMapsWriteReviewURL: "javascript:alert(1)",
				SuggestedReviewText: "review <text> & more +\x00",
				PhotoDir:            "photos/place-a-101",
				Photos: []PhotoExport{
					{ID: 1, LocalPath: "photos/place a 美味/01-%zz%2f.jpg", Description: "desc & \"quoted\"", FavoriteDish: true},
					{ID: 2, LocalPath: "data:image/jpeg;base64,xxx"},
					{ID: 3},
				},
			},
			{BusinessID: 102, Name: "Plain", Category: "XX", Score: 3.0, SuggestedStars: 1, PhotoDir: "photos//nested/../x"},
		},
		Summary: Summary{Categories: []string{"RES", "XX"}},
	}
	data := buildHelperRenderData(t.TempDir())

	var want, got bytes.Buffer
	if err := tmpl.Execute(&want, map[string]any{
		"Username":     ds.User.Username,
		"ExportedAt":   ds.ExportedAt,
		"OutputAbs":    data.outputAbs,
		"Places":       templateHelperPlaces(ds, data.outputAbs),
		"Categories":   ds.Summary.Categories,
		"SeedDoneJSON": template.JS(data.seedDoneJSON),
	}); err != nil {
		t.Fatal(err)
	}
	if err := renderStaticForTest(&got, ds, data); err != nil {
		t.Fatal(err)
	}
	normalized := strings.ReplaceAll(want.String(), "\r\n", "\n")
	if normalized != got.String() {
		a, b := normalized, got.String()
		n := min(len(a), len(b))
		i := 0
		for i < n && a[i] == b[i] {
			i++
		}
		lo := max(0, i-80)
		t.Fatalf("output mismatch at byte %d of %d/%d:\ntemplate: %q\nstatic:   %q", i, len(a), len(b), a[lo:min(len(a), i+120)], b[lo:min(len(b), i+120)])
	}
}

func TestStaticHelperEscapesInjectedHTML(t *testing.T) {
	ds := &Dataset{
		ExportedAt: "2026-01-01T00:00:00Z",
		User:       UserSummary{Username: `<script>alert(1)</script>`},
		Places: []PlaceExport{
			{BusinessID: 1, Name: `<img src=x onerror=alert(1)>`, Category: "RES", Score: 5, SuggestedReviewText: `</textarea><script>evil()</script>`},
		},
	}
	var got bytes.Buffer
	if err := renderStaticForTest(&got, ds, buildHelperRenderData(t.TempDir())); err != nil {
		t.Fatal(err)
	}
	out := got.String()
	for _, bad := range []string{`<script>alert(1)</script>`, `<img src=x onerror=alert(1)>`, `</textarea><script>`} {
		if strings.Contains(out, bad) {
			t.Fatalf("unescaped injection %q present in output", bad)
		}
	}
	if !strings.Contains(out, `&lt;img src=x onerror=alert(1)&gt;`) {
		t.Fatal("expected escaped place name")
	}
}
