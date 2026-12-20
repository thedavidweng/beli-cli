package app

import (
	"context"
	"sync"

	"github.com/thedavidweng/beli-cli/internal/beli"
)

// FetchBookmarksByCategories fetches bookmarks for each category in parallel
// and concatenates them in category order. The first category error fails the
// whole call.
func FetchBookmarksByCategories(ctx context.Context, client *beli.Client, uid string, cats []string) ([]beli.Bookmark, error) {
	perCat := make([][]beli.Bookmark, len(cats))
	errs := make([]error, len(cats))
	var wg sync.WaitGroup
	wg.Add(len(cats))
	for i, cat := range cats {
		go func() {
			defer wg.Done()
			perCat[i], errs[i] = client.GetBookmarks(ctx, uid, cat)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	total := 0
	for _, items := range perCat {
		total += len(items)
	}
	all := make([]beli.Bookmark, 0, total)
	for _, items := range perCat {
		all = append(all, items...)
	}
	return all, nil
}
