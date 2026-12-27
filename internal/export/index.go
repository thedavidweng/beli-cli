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
	noteIdx    []int
	noteSpans  map[int][2]int
	photoRefs  []photoRef
	photoSpans map[int][2]int
}

type photoRef struct {
	idx int
	url string
}

func buildContentIndex(photos []beli.Photo, notes []beli.TextNote) *contentIndex {
	idx := &contentIndex{}

	active := make([]int, 0, len(notes))
	for i := range notes {
		n := &notes[i]
		if n.EndDT != nil && strings.TrimSpace(*n.EndDT) != "" {
			continue
		}
		if strings.TrimSpace(n.Value) == "" {
			continue
		}
		active = append(active, i)
	}
	slices.SortFunc(active, func(x, y int) int {
		a, b := &notes[x], &notes[y]
		return cmp.Or(
			cmp.Compare(a.Business, b.Business),
			strings.Compare(a.StartDT, b.StartDT),
			cmp.Compare(a.ID, b.ID),
		)
	})
	idx.noteIdx = active
	idx.noteSpans = make(map[int][2]int, len(active))
	for i, noteIndex := range active {
		business := notes[noteIndex].Business
		span, ok := idx.noteSpans[business]
		if !ok {
			span = [2]int{i, i}
		}
		span[1] = i + 1
		idx.noteSpans[business] = span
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
	slices.SortFunc(refs, func(x, y photoRef) int {
		a, b := &photos[x.idx], &photos[y.idx]
		return cmp.Or(
			cmp.Compare(a.Business, b.Business),
			cmp.Compare(a.Order, b.Order),
			cmp.Compare(a.ID, b.ID),
		)
	})
	idx.photoRefs = refs
	idx.photoSpans = make(map[int][2]int, len(refs))
	for pos := range refs {
		biz := photos[refs[pos].idx].Business
		span, ok := idx.photoSpans[biz]
		if !ok {
			span = [2]int{pos, pos}
		}
		span[1] = pos + 1
		idx.photoSpans[biz] = span
	}
	return idx
}

func (idx *contentIndex) notesFor(business int) []int {
	span, ok := idx.noteSpans[business]
	if !ok {
		return nil
	}
	return idx.noteIdx[span[0]:span[1]]
}

func (idx *contentIndex) photoSpan(business int) (start, end int, ok bool) {
	span, found := idx.photoSpans[business]
	return span[0], span[1], found
}
