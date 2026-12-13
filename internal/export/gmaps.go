package export

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"path/filepath"
	"strings"
)

type StarThresholds struct {
	Five  float64
	Four  float64
	Three float64
	Two   float64
}

func DefaultStarThresholds() StarThresholds {
	return StarThresholds{Five: 8.5, Four: 7.0, Three: 5.0, Two: 3.0}
}

func ParseStarThresholds(spec string) (StarThresholds, error) {
	if strings.TrimSpace(spec) == "" {
		return DefaultStarThresholds(), nil
	}
	var t StarThresholds
	n, err := fmt.Sscanf(spec, "%f,%f,%f,%f", &t.Five, &t.Four, &t.Three, &t.Two)
	if err != nil || n != 4 {
		return StarThresholds{}, fmt.Errorf("invalid star thresholds %q: expected four comma-separated numbers like 8.5,7.0,5.0,3.0", spec)
	}
	if !(t.Five > t.Four && t.Four > t.Three && t.Three > t.Two && t.Two >= 0) {
		return StarThresholds{}, fmt.Errorf("star thresholds must strictly decrease: %q", spec)
	}
	return t, nil
}

func ScoreToStars(score float64, t StarThresholds) int {
	switch {
	case score >= t.Five:
		return 5
	case score >= t.Four:
		return 4
	case score >= t.Three:
		return 3
	case score >= t.Two:
		return 2
	default:
		return 1
	}
}

func GoogleMapsPlaceURL(placeID string, lat, lng float64, name string) string {
	q := strings.TrimSpace(name)
	if q == "" && (lat != 0 || lng != 0) {
		q = fmt.Sprintf("%.6f,%.6f", lat, lng)
	}
	if pid := strings.TrimSpace(placeID); pid != "" {
		if q == "" {
			q = pid
		}
		return "https://www.google.com/maps/search/?api=1&query=" + url.QueryEscape(q) + "&query_place_id=" + url.QueryEscape(pid)
	}
	if lat != 0 || lng != 0 {
		return fmt.Sprintf("https://www.google.com/maps/search/?api=1&query=%.6f,%.6f", lat, lng)
	}
	return "https://www.google.com/maps/search/?api=1&query=" + url.QueryEscape(name)
}

func GoogleMapsWriteReviewURL(placeID string) string {
	pid := strings.TrimSpace(placeID)
	if pid == "" {
		return ""
	}
	return "https://search.google.com/local/writereview?placeid=" + url.QueryEscape(pid)
}

func BuildSuggestedReviewText(notes string, photos []PhotoExport) string {
	var parts []string
	trimmedNotes := strings.TrimSpace(notes)
	if trimmedNotes != "" {
		parts = append(parts, trimmedNotes)
	}

	notesLower := strings.ToLower(trimmedNotes)
	var dishes []string
	seen := make(map[string]struct{})
	for _, p := range photos {
		desc := strings.TrimSpace(p.Description)
		if desc == "" {
			continue
		}
		key := strings.ToLower(desc)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		if trimmedNotes != "" && strings.Contains(notesLower, key) {
			continue
		}
		if p.FavoriteDish {
			dishes = append(dishes, desc+" (favorite)")
		} else {
			dishes = append(dishes, desc)
		}
	}
	if len(dishes) > 0 {
		if len(parts) > 0 {
			parts = append(parts, "Dishes: "+strings.Join(dishes, ", "))
		} else {
			parts = append(parts, "Ordered: "+strings.Join(dishes, ", "))
		}
	}
	return strings.Join(parts, "\n\n")
}

type helperViewData struct {
	Username     string
	ExportedAt   string
	OutputAbs    string
	Places       []helperPlaceView
	Categories   []string
	SeedDoneJSON template.JS
}

type helperPlaceView struct {
	PlaceExport
	StarsOn        string
	StarsOff       string
	ScoreTier      string
	AbsPhotoDir    string
	HasNotes       bool
	HasPhotos      bool
	LocationString string
}

var starGlyphs = [6]string{"", "★", "★★", "★★★", "★★★★", "★★★★★"}

var categoryLabels = map[string]string{
	"RES": "Restaurant",
	"BAR": "Bar",
	"COF": "Coffee & tea",
	"DES": "Dessert",
	"BAK": "Bakery",
}

func categoryLabel(code string) string {
	if l, ok := categoryLabels[code]; ok {
		return l
	}
	return code
}

func scoreTier(score float64) string {
	switch {
	case score >= 7:
		return "hi"
	case score >= 4:
		return "mid"
	default:
		return "lo"
	}
}

func WriteGoogleMapsHelperHTML(w io.Writer, ds *Dataset, outputDir string) error {
	absOut, err := filepath.Abs(outputDir)
	if err != nil {
		absOut = outputDir
	}

	views := make([]helperPlaceView, 0, len(ds.Places))
	for i := range ds.Places {
		p := ds.Places[i]
		absPhotoDir := ""
		if p.PhotoDir != "" {
			absPhotoDir = filepath.Join(absOut, filepath.FromSlash(p.PhotoDir))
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
		views = append(views, helperPlaceView{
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

	seedIDs := []int{}
	if prog, err := LoadProgress(outputDir); err == nil && len(prog.CompletedBusinessIDs) > 0 {
		seedIDs = prog.CompletedBusinessIDs
	}
	seedRaw, err := json.Marshal(seedIDs)
	if err != nil {
		seedRaw = []byte("[]")
	}

	data := helperViewData{
		Username:     ds.User.Username,
		ExportedAt:   ds.ExportedAt,
		OutputAbs:    absOut,
		Places:       views,
		Categories:   ds.Summary.Categories,
		SeedDoneJSON: template.JS(seedRaw),
	}
	return helperHTMLTmpl.Execute(w, data)
}

//go:embed templates/gmaps_helper.html
var helperHTMLTemplate string

var helperHTMLTmpl = template.Must(template.New("gmaps-helper").Funcs(template.FuncMap{"catLabel": categoryLabel}).Parse(helperHTMLTemplate))
