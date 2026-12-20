package beli

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

func getResults[T any](ctx context.Context, c *Client, firstURL string) ([]T, error) {
	return getPaginatedResults[T](ctx, c, firstURL)
}

func getPaginatedResults[T any](ctx context.Context, c *Client, firstURL string) ([]T, error) {
	first, err := fetchPage[T](ctx, c, firstURL)
	if err != nil {
		return nil, err
	}

	all := append([]T(nil), first.Results...)
	next := cleanNextURL(first.Next)
	if next == "" {
		return all, nil
	}

	pageSize := len(first.Results)
	template, nextPage, ok := numberedPageTemplate(next, 0)
	totalPages := 0
	if first.Count > 0 && pageSize > 0 {
		totalPages = (first.Count + pageSize - 1) / pageSize
	}
	if !ok || totalPages < nextPage {
		return getRemainingPagesSequential(ctx, c, all, next)
	}

	parallel, err := prefetchNumberedPages[T](ctx, c, template, nextPage, totalPages)
	if err != nil {
		return nil, err
	}
	for page := nextPage; page <= totalPages; page++ {
		all = append(all, parallel[page]...)
	}
	return all, nil
}

func fetchPage[T any](ctx context.Context, c *Client, pageURL string) (PaginatedResponse[T], error) {
	var page PaginatedResponse[T]
	err := c.doPagedJSON(ctx, http.MethodGet, pageURL, nil, true, &page)
	return page, err
}

func cleanNextURL(next *string) string {
	if next == nil {
		return ""
	}
	return strings.TrimSpace(*next)
}

func numberedPageTemplate(rawURL string, page int) (template string, current int, ok bool) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", 0, false
	}
	q := u.Query()
	pageNumber, err := strconv.Atoi(q.Get("page"))
	current = pageNumber
	if err != nil || current < 1 {
		return "", 0, false
	}
	if page == 0 {
		return rawURL, current, true
	}
	rawQuery, replaced := replaceRawQueryPage(u.RawQuery, page)
	if !replaced {
		return "", 0, false
	}
	u.RawQuery = rawQuery
	return u.String(), current, true
}

func replaceRawQueryPage(rawQuery string, page int) (string, bool) {
	parts := strings.Split(rawQuery, "&")
	replaced := false
	for i, part := range parts {
		key, _, _ := strings.Cut(part, "=")
		if key != "page" {
			continue
		}
		parts[i] = key + "=" + strconv.Itoa(page)
		replaced = true
	}
	return strings.Join(parts, "&"), replaced
}

type numberedPageResult[T any] struct {
	page    int
	results []T
	err     error
}

func prefetchNumberedPages[T any](ctx context.Context, c *Client, template string, firstPage, totalPages int) (map[int][]T, error) {
	pageCount := totalPages - firstPage + 1
	jobs := make(chan int, pageCount)
	for page := firstPage; page <= totalPages; page++ {
		jobs <- page
	}
	close(jobs)

	workerCount := min(maxReadBurst, pageCount)
	results := make(chan numberedPageResult[T], pageCount)
	fetchCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	for range workerCount {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for page := range jobs {
				pageURL, _, ok := numberedPageTemplate(template, page)
				if !ok {
					results <- numberedPageResult[T]{page: page, err: errInvalidPageTemplate}
					cancel()
					continue
				}
				env, err := fetchPage[T](fetchCtx, c, pageURL)
				if err != nil {
					cancel()
				}
				results <- numberedPageResult[T]{page: page, results: env.Results, err: err}
			}
		}()
	}
	wg.Wait()
	close(results)

	out := make(map[int][]T, pageCount)
	var firstErr error
	for result := range results {
		if result.err != nil && firstErr == nil {
			firstErr = result.err
		}
		out[result.page] = result.results
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

var errInvalidPageTemplate = errString("invalid numbered pagination template")

type errString string

func (e errString) Error() string { return string(e) }

func getRemainingPagesSequential[T any](ctx context.Context, c *Client, all []T, nextURL string) ([]T, error) {
	for nextURL != "" {
		page, err := fetchPage[T](ctx, c, nextURL)
		if err != nil {
			return nil, err
		}
		all = append(all, page.Results...)
		nextURL = cleanNextURL(page.Next)
	}
	return all, nil
}
