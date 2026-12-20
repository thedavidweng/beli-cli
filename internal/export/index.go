package export

import (
	"cmp"
	"slices"
	"strings"

	"github.com/thedavidweng/beli-cli/internal/beli"
)

// contentIndex groups notes and photos by business with a single global sort
// each, so assembly never re-sorts per place or copies beli.Photo structs.
type contentIndex struct {
	notes      []beli.TextNote
	noteSpans  map[int][2]int
	photoIdx   []int
	photoURLs  []string
	photoSpans map[int][2]int
}

func buildContentIndex(photos []beli.Photo, notes []beli.TextNote) *contentIndex {
	idx := &contentIndex{}

	active := make([]beli.TextNote, 0, len(notes))
	for i := range notes {
		n := &notes[i]
		if n.EndDT != nil && strings.TrimSpace(*n.EndDT) != "" {
			continue
		}
		if strings.TrimSpace(n.Value) == "" {
			continue
		}
		active = append(active, *n)
	}
	slices.SortStableFunc(active, func(a, b beli.TextNote) int {
		return cmp.Or(
			cmp.Compare(a.Business, b.Business),
			strings.Compare(a.StartDT, b.StartDT),
			cmp.Compare(a.ID, b.ID),
		)
	})
	idx.notes = active
	idx.noteSpans = make(map[int][2]int, len(active))
	for i, n := range active {
		span, ok := idx.noteSpans[n.Business]
		if !ok {
			span = [2]int{i, i}
		}
		span[1] = i + 1
		idx.noteSpans[n.Business] = span
	}

	type photoRef struct {
		idx int
		url string
	}
	refs := make([]photoRef, 0, len(photos))
	for i := range photos {
		p := &photos[i]
		if p.Status != "" && !strings.EqualFold(p.Status, "ACTIVE") {
			continue
		}
		imageURL := p.BestImageURL()
		if imageURL == "" {
			continue
		}
		refs = append(refs, photoRef{idx: i, url: imageURL})
	}
	slices.SortStableFunc(refs, func(x, y photoRef) int {
		a, b := &photos[x.idx], &photos[y.idx]
		return cmp.Or(
			cmp.Compare(a.Business, b.Business),
			cmp.Compare(a.Order, b.Order),
			cmp.Compare(a.ID, b.ID),
		)
	})
	order := make([]int, len(refs))
	sortedURLs := make([]string, len(refs))
	for pos, ref := range refs {
		order[pos] = ref.idx
		sortedURLs[pos] = ref.url
	}
	idx.photoIdx = order
	idx.photoURLs = sortedURLs
	idx.photoSpans = make(map[int][2]int, len(order))
	for pos, photoIndex := range order {
		biz := photos[photoIndex].Business
		span, ok := idx.photoSpans[biz]
		if !ok {
			span = [2]int{pos, pos}
		}
		span[1] = pos + 1
		idx.photoSpans[biz] = span
	}
	return idx
}

func (idx *contentIndex) notesFor(business int) []beli.TextNote {
	span, ok := idx.noteSpans[business]
	if !ok {
		return nil
	}
	return idx.notes[span[0]:span[1]]
}

func (idx *contentIndex) photoSpan(business int) (start, end int, ok bool) {
	span, found := idx.photoSpans[business]
	return span[0], span[1], found
}
