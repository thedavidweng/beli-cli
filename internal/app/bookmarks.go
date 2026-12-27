package app

import (
	"context"
	"sync"

	"github.com/thedavidweng/beli-cli/internal/beli"
)

// FetchBookmarksByCategories fetches bookmarks for each category in parallel
// and concatenates them in category order. The first error cancels the rest.
func FetchBookmarksByCategories(ctx context.Context, client *beli.Client, uid string, cats []string) ([]beli.Bookmark, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	perCat := make([][]beli.Bookmark, len(cats))
	errCh := make(chan error, 1)
	var wg sync.WaitGroup
	wg.Add(len(cats))
	for i, cat := range cats {
		go func() {
			defer wg.Done()
			var err error
			perCat[i], err = client.GetBookmarks(ctx, uid, cat)
			if err != nil {
				select {
				case errCh <- err:
					cancel()
				default:
				}
			}
		}()
	}
	wg.Wait()
	select {
	case err := <-errCh:
		return nil, err
	default:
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
