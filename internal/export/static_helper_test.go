package export

import (
	"bytes"
	_ "embed"
	"html/template"
	"strings"
	"testing"
)

//go:embed templates/gmaps_helper.html
var helperHTMLTemplateRef string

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
				BusinessID: 101, Name: `Place "A" & <Bistro>`, Category: "RES", City: "Seattle", Country: "US", Neighborhood: "Capitol Hill",
				Score: 9.04, SuggestedStars: 5, LatestVisitDate: "2026-01-02", Notes: "n",
				GoogleMapsURL: "https://www.google.com/maps/search/?api=1&query=x&query_place_id=p", GoogleMapsWriteReviewURL: "https://search.google.com/local/writereview?placeid=p",
				SuggestedReviewText: "review <text> & more",
				PhotoDir:            "photos/place-a-101",
				Photos: []PhotoExport{
					{ID: 1, LocalPath: "photos/place-a-101/01-1.jpg", Description: "desc & \"quoted\"", FavoriteDish: true},
					{ID: 2, LocalPath: "photos/place-a-101/02-2.jpg"},
					{ID: 3},
				},
			},
			{BusinessID: 102, Name: "Plain", Category: "XX", Score: 3.0, SuggestedStars: 1},
		},
		Summary: Summary{Categories: []string{"RES", "XX"}},
	}
	data := buildHelperViewData(ds, t.TempDir())

	var want, got bytes.Buffer
	if err := tmpl.Execute(&want, map[string]any{
		"Username":     data.Username,
		"ExportedAt":   data.ExportedAt,
		"OutputAbs":    data.OutputAbs,
		"Places":       data.Places,
		"Categories":   data.Categories,
		"SeedDoneJSON": template.JS(data.SeedDoneJSON),
	}); err != nil {
		t.Fatal(err)
	}
	if err := renderHelperHTMLStatic(&got, data); err != nil {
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
	if err := renderHelperHTMLStatic(&got, buildHelperViewData(ds, t.TempDir())); err != nil {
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
