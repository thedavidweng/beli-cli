package export

import (
	"cmp"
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
	places := make([]PlaceExport, len(rankings))
	keep := make([]bool, len(rankings))

	buildPlace := func(i int) bool {
		r := &rankings[i]
		b := &r.Business
		score := r.Value
		if r.Score != nil {
			score = *r.Score
		}

		bizNotes := idx.notesFor(b.ID)
		var notesSB strings.Builder
		for j, noteIndex := range bizNotes {
			if j > 0 {
				notesSB.WriteString("\n\n")
			}
			notesSB.WriteString(strings.TrimSpace(notes[noteIndex].Value))
		}
		joinedNotes := notesSB.String()

		spanStart, spanEnd, hasPhotos := idx.photoSpan(b.ID)
		photoCount := 0
		if hasPhotos {
			photoCount = spanEnd - spanStart
		}

		if opts.OnlyWithContent && joinedNotes == "" && photoCount == 0 {
			return false
		}

		dirSlug := slugWithID(Slugify(b.Name), b.ID)
		photoDir := ""
		exportedPhotos := make([]PhotoExport, 0, photoCount)
		if photoCount > 0 {
			photoDir = "photos/" + dirSlug
			for pos := spanStart; pos < spanEnd; pos++ {
				ref := &idx.photoRefs[pos]
				p := &photos[ref.idx]
				imageURL := ref.url
				ext := photoExt(imageURL)
				exportedPhotos = append(exportedPhotos, PhotoExport{
					ID:           p.ID,
					Order:        p.Order,
					Description:  strings.TrimSpace(p.Description),
					FavoriteDish: bool(p.FavoriteDish),
					CreatedAt:    p.CreatedAt,
					ImageURL:     imageURL,
					LocalPath:    photoPath(photoDir, pos-spanStart+1, p.ID, ext),
				})
			}
		}

		out := &places[i]
		*out = PlaceExport{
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
		return true
	}

	workers := min(max(opts.Concurrency, 1), len(rankings))
	if workers <= 1 {
		for i := range rankings {
			keep[i] = buildPlace(i)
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
					keep[i] = buildPlace(i)
				}
			}()
		}
		wg.Wait()
	}

	var placesWithNotes, placesWithPhotos, totalPhotos int
	keptCount := 0
	for i := range places {
		if !keep[i] {
			continue
		}
		p := &places[i]
		if p.Notes != "" {
			placesWithNotes++
		}
		if len(p.Photos) > 0 {
			placesWithPhotos++
			totalPhotos += len(p.Photos)
		}
		if keptCount != i {
			places[keptCount] = places[i]
		}
		keptCount++
	}
	if keptCount < len(places) {
		clear(places[keptCount:])
	}
	places = places[:keptCount]

	order := make([]int, keptCount)
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(x, y int) int {
		a, b := &places[x], &places[y]
		return cmp.Or(
			cmp.Compare(b.Score, a.Score),
			strings.Compare(a.Name, b.Name),
		)
	})
	clear(keep[:keptCount])
	for start := range order {
		if keep[start] {
			continue
		}
		if order[start] == start {
			keep[start] = true
			continue
		}
		tmp := places[start]
		cur := start
		for {
			src := order[cur]
			if src == start {
				places[cur] = tmp
				keep[cur] = true
				break
			}
			places[cur] = places[src]
			keep[cur] = true
			cur = src
		}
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
	var buf [64]byte
	written := 0
	prevDash := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 {
			return slugifyUnicodeTail(s, i, buf[:written], written, prevDash)
		}
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			if written == 64 {
				break
			}
			buf[written] = c
			written++
			prevDash = false
		} else if written > 0 && written < 64 && !prevDash {
			buf[written] = '-'
			written++
			prevDash = true
		}
	}
	if written > 0 && buf[written-1] == '-' {
		written--
	}
	if written == 0 {
		return "place"
	}
	return string(buf[:written])
}

func slugifyUnicodeTail(s string, start int, prefix []byte, written int, prevDash bool) string {
	var b strings.Builder
	b.Grow(min(len(s), 96))
	_, _ = b.Write(prefix)
	for _, r := range s[start:] {
		r = unicode.ToLower(r)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if written == 64 {
				break
			}
			b.WriteRune(r)
			written++
			prevDash = false
		} else if written > 0 && written < 64 && !prevDash {
			b.WriteByte('-')
			written++
			prevDash = true
		}
	}
	out := strings.TrimSuffix(b.String(), "-")
	if out == "" {
		return "place"
	}
	return out
}

func slugWithID(slug string, id int) string {
	var buf [288]byte
	b := buf[:0]
	b = append(b, slug...)
	b = append(b, '-')
	b = strconv.AppendInt(b, int64(id), 10)
	return string(b)
}

func photoPath(photoDir string, position, id int, ext string) string {
	var buf [384]byte
	b := buf[:0]
	b = append(b, photoDir...)
	b = append(b, '/')
	if position < 10 {
		b = append(b, '0', byte('0'+position))
	} else {
		b = strconv.AppendInt(b, int64(position), 10)
	}
	b = append(b, '-')
	b = strconv.AppendInt(b, int64(id), 10)
	b = append(b, ext...)
	return string(b)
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
