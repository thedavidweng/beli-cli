package export

import (
	"bufio"
	"encoding/json"
	"fmt"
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
	trimmedNotes := strings.TrimSpace(notes)
	hasDescriptions := false
	for i := range photos {
		if strings.TrimSpace(photos[i].Description) != "" {
			hasDescriptions = true
			break
		}
	}
	if !hasDescriptions {
		return trimmedNotes
	}

	var parts []string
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

type helperRenderData struct {
	outputAbs    string
	seedDoneJSON string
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

func buildHelperRenderData(outputDir string) helperRenderData {
	absOut, err := filepath.Abs(outputDir)
	if err != nil {
		absOut = outputDir
	}
	seedIDs := []int{}
	if prog, err := LoadProgress(outputDir); err == nil && len(prog.CompletedBusinessIDs) > 0 {
		seedIDs = prog.CompletedBusinessIDs
	}
	seedRaw, err := json.Marshal(seedIDs)
	if err != nil {
		seedRaw = []byte("[]")
	}
	return helperRenderData{outputAbs: absOut, seedDoneJSON: string(seedRaw)}
}

func WriteGoogleMapsHelperHTML(w io.Writer, ds *Dataset, outputDir string) error {
	data := buildHelperRenderData(outputDir)
	if bw, ok := w.(*bufio.Writer); ok {
		return renderHelperHTMLStatic(bw, ds, data)
	}
	bw := acquireBufioWriter(w)
	err := renderHelperHTMLStatic(bw, ds, data)
	if flushErr := bw.Flush(); err == nil {
		err = flushErr
	}
	releaseBufioWriter(bw)
	return err
}
