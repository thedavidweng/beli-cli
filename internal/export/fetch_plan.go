package export

// DataNeed is a bitmask describing which upstream datasets a run requires.
type DataNeed uint8

const (
	NeedRankings DataNeed = 1 << iota
	NeedBookmarks
	NeedPhotos
	NeedNotes
	NeedLabels

	// needDefault is used when Options.DataNeed is zero: the full export pulls
	// every dataset except bookmarks, which stay opt-in via IncludeBookmarks.
	needDefault = NeedRankings | NeedPhotos | NeedNotes | NeedLabels
)

func (n DataNeed) resolve() DataNeed {
	if n == 0 {
		return needDefault
	}
	return n | NeedRankings
}

// FetchPlan is the output of the plan stage: exactly which categories and
// endpoints the fetch stage must hit.
type FetchPlan struct {
	Categories []string
	Need       DataNeed
}

func (p FetchPlan) wantPhotos() bool    { return p.Need&NeedPhotos != 0 }
func (p FetchPlan) wantNotes() bool     { return p.Need&NeedNotes != 0 }
func (p FetchPlan) wantBookmarks() bool { return p.Need&NeedBookmarks != 0 }

func buildFetchPlan(categories []string, need DataNeed, includeBookmarks bool) FetchPlan {
	need = need.resolve()
	if !includeBookmarks {
		need &^= NeedBookmarks
	} else {
		need |= NeedBookmarks
	}
	return FetchPlan{Categories: categories, Need: need}
}
