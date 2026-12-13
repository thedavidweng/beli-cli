package export

import (
	"cmp"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/thedavidweng/beli-cli/internal/beli"
)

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
		slices.Sort(out)
		return out
	}
	out := make([]string, 0, len(discovered))
	for c := range discovered {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}

type exportPhoto struct {
	beli.Photo
	imageURL string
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
	notesByBiz := make(map[int][]beli.TextNote, len(notes))
	for _, n := range notes {
		if n.EndDT != nil && strings.TrimSpace(*n.EndDT) != "" {
			continue
		}
		if strings.TrimSpace(n.Value) == "" {
			continue
		}
		notesByBiz[n.Business] = append(notesByBiz[n.Business], n)
	}

	photosByBiz := make(map[int][]exportPhoto, len(photos))
	for i := range photos {
		p := &photos[i]
		if p.Status != "" && !strings.EqualFold(p.Status, "ACTIVE") {
			continue
		}
		imageURL := p.BestImageURL()
		if imageURL == "" {
			continue
		}
		photosByBiz[p.Business] = append(photosByBiz[p.Business], exportPhoto{Photo: *p, imageURL: imageURL})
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
		slices.SortFunc(bizNotes, func(a, b beli.TextNote) int {
			return strings.Compare(a.StartDT, b.StartDT)
		})
		noteParts := make([]string, 0, len(bizNotes))
		for _, n := range bizNotes {
			noteParts = append(noteParts, strings.TrimSpace(n.Value))
		}
		joinedNotes := strings.Join(noteParts, "\n\n")

		bizPhotos := photosByBiz[b.ID]
		slices.SortFunc(bizPhotos, func(a, b exportPhoto) int {
			return cmp.Or(
				cmp.Compare(a.Order, b.Order),
				cmp.Compare(a.ID, b.ID),
			)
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
				ext := photoExt(p.imageURL)
				relPath := path.Join(photoDir, fmt.Sprintf("%02d-%d%s", idx+1, p.ID, ext))
				exportedPhotos = append(exportedPhotos, PhotoExport{
					ID:           p.ID,
					Order:        p.Order,
					Description:  strings.TrimSpace(p.Description),
					FavoriteDish: bool(p.FavoriteDish),
					CreatedAt:    p.CreatedAt,
					ImageURL:     p.imageURL,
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

	slices.SortFunc(places, func(a, b PlaceExport) int {
		return cmp.Or(
			cmp.Compare(b.Score, a.Score),
			strings.Compare(a.Name, b.Name),
		)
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

func Slugify(s string) string {
	var b strings.Builder
	b.Grow(min(len(s), 96))
	runesWritten := 0
	prevDash := false
	for _, r := range s {
		r = unicode.ToLower(r)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if runesWritten == 64 {
				break
			}
			b.WriteRune(r)
			runesWritten++
			prevDash = false
		} else if runesWritten > 0 && runesWritten < 64 && !prevDash {
			b.WriteByte('-')
			runesWritten++
			prevDash = true
		}
	}
	out := strings.TrimSuffix(b.String(), "-")
	if out == "" {
		return "place"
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
