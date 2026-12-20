package export

import (
	"cmp"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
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
	idx := buildContentIndex(photos, notes)

	var placesWithNotes, placesWithPhotos, totalPhotos int

	buildPlace := func(i int) *PlaceExport {
		r := &rankings[i]
		b := &r.Business
		score := r.Value
		if r.Score != nil {
			score = *r.Score
		}

		bizNotes := idx.notesFor(b.ID)
		var notesSB strings.Builder
		for j := range bizNotes {
			if j > 0 {
				notesSB.WriteString("\n\n")
			}
			notesSB.WriteString(strings.TrimSpace(bizNotes[j].Value))
		}
		joinedNotes := notesSB.String()

		spanStart, spanEnd, hasPhotos := idx.photoSpan(b.ID)
		photoCount := 0
		if hasPhotos {
			photoCount = spanEnd - spanStart
		}

		if opts.OnlyWithContent && joinedNotes == "" && photoCount == 0 {
			return nil
		}

		dirSlug := Slugify(b.Name) + "-" + strconv.Itoa(b.ID)
		photoDir := ""
		exportedPhotos := make([]PhotoExport, 0, photoCount)
		if photoCount > 0 {
			photoDir = path.Join("photos", dirSlug)
			for pos := spanStart; pos < spanEnd; pos++ {
				p := &photos[idx.photoIdx[pos]]
				imageURL := idx.photoURLs[pos]
				ext := photoExt(imageURL)
				relPath := photoDir + "/" + twoDigit(pos-spanStart+1) + "-" + strconv.Itoa(p.ID) + ext
				exportedPhotos = append(exportedPhotos, PhotoExport{
					ID:           p.ID,
					Order:        p.Order,
					Description:  strings.TrimSpace(p.Description),
					FavoriteDish: bool(p.FavoriteDish),
					CreatedAt:    p.CreatedAt,
					ImageURL:     imageURL,
					LocalPath:    relPath,
				})
			}
		}

		return &PlaceExport{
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
		}
	}

	results := make([]*PlaceExport, len(rankings))
	workers := min(max(opts.Concurrency, 1), len(rankings))
	if workers <= 1 {
		for i := range rankings {
			results[i] = buildPlace(i)
		}
	} else {
		var wg sync.WaitGroup
		chunk := (len(rankings) + workers - 1) / workers
		for w := 0; w < workers; w++ {
			lo := w * chunk
			hi := min(lo+chunk, len(rankings))
			if lo >= hi {
				break
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := lo; i < hi; i++ {
					results[i] = buildPlace(i)
				}
			}()
		}
		wg.Wait()
	}
	kept := make([]*PlaceExport, 0, len(results))
	for i := range results {
		p := results[i]
		if p == nil {
			continue
		}
		if p.Notes != "" {
			placesWithNotes++
		}
		if len(p.Photos) > 0 {
			placesWithPhotos++
			totalPhotos += len(p.Photos)
		}
		kept = append(kept, p)
	}

	slices.SortFunc(kept, func(a, b *PlaceExport) int {
		return cmp.Or(
			cmp.Compare(b.Score, a.Score),
			strings.Compare(a.Name, b.Name),
		)
	})
	places := make([]PlaceExport, len(kept))
	for i, p := range kept {
		places[i] = *p
	}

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
	pathPart := rawURL
	if i := strings.IndexAny(pathPart, "?#"); i >= 0 {
		pathPart = pathPart[:i]
	}
	dot := strings.LastIndexByte(pathPart, '.')
	slash := strings.LastIndexByte(pathPart, '/')
	if dot < 0 || dot < slash {
		return ".jpg"
	}
	ext := strings.ToLower(pathPart[dot:])
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".heic":
		return ext
	default:
		return ".jpg"
	}
}

func twoDigit(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}
