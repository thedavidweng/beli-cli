package beli

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

type PaginatedResponse[T any] struct {
	Count    int     `json:"count"`
	Next     *string `json:"next"`
	Previous *string `json:"previous"`
	Results  []T     `json:"results"`
}

func getPaginatedResults[T any](ctx context.Context, c *Client, firstURL string) ([]T, error) {
	first, err := fetchPage[T](ctx, c, firstURL)
	if err != nil {
		return nil, err
	}

	capacity := len(first.Results)
	if first.Count > capacity {
		capacity = first.Count
	}
	all := make([]T, len(first.Results), capacity)
	copy(all, first.Results)
	next := cleanNextURL(first.Next)
	if next == "" {
		return all, nil
	}

	pageSize := len(first.Results)
	template, ok := splitPageURLTemplate(next)
	nextPage := template.current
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
	for _, results := range parallel {
		all = append(all, results...)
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

type pageURLTemplate struct {
	prefix  string
	suffix  string
	current int
}

func (t pageURLTemplate) url(page int) string {
	return t.prefix + strconv.Itoa(page) + t.suffix
}

func splitPageURLTemplate(rawURL string) (pageURLTemplate, bool) {
	queryStart := strings.IndexByte(rawURL, '?')
	if queryStart < 0 {
		return pageURLTemplate{}, false
	}
	queryEnd := len(rawURL)
	if fragmentOffset := strings.IndexByte(rawURL[queryStart+1:], '#'); fragmentOffset >= 0 {
		queryEnd = queryStart + 1 + fragmentOffset
	}

	for partStart := queryStart + 1; partStart <= queryEnd; {
		partEnd := queryEnd
		if ampOffset := strings.IndexByte(rawURL[partStart:queryEnd], '&'); ampOffset >= 0 {
			partEnd = partStart + ampOffset
		}
		part := rawURL[partStart:partEnd]
		if strings.HasPrefix(part, "page=") {
			valueStart := partStart + len("page=")
			valueEnd := valueStart
			for valueEnd < partEnd && rawURL[valueEnd] >= '0' && rawURL[valueEnd] <= '9' {
				valueEnd++
			}
			if valueEnd > valueStart && valueEnd == partEnd {
				current, err := strconv.Atoi(rawURL[valueStart:valueEnd])
				if err == nil && current >= 1 {
					return pageURLTemplate{
						prefix:  rawURL[:valueStart],
						suffix:  rawURL[valueEnd:],
						current: current,
					}, true
				}
			}
		}
		if partEnd == queryEnd {
			break
		}
		partStart = partEnd + 1
	}
	return pageURLTemplate{}, false
}

func prefetchNumberedPages[T any](ctx context.Context, c *Client, template pageURLTemplate, firstPage, totalPages int) ([][]T, error) {
	pageCount := totalPages - firstPage + 1
	jobs := make(chan int, pageCount)
	for page := firstPage; page <= totalPages; page++ {
		jobs <- page
	}
	close(jobs)

	workerCount := min(maxReadBurst, pageCount)
	results := make([][]T, pageCount)
	fetchCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var firstErr error
	var errOnce sync.Once
	var wg sync.WaitGroup
	for range workerCount {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for page := range jobs {
				if err := fetchCtx.Err(); err != nil {
					errOnce.Do(func() { firstErr = err })
					continue
				}
				env, err := fetchPage[T](fetchCtx, c, template.url(page))
				if err != nil {
					errOnce.Do(func() { firstErr = err })
					cancel()
					continue
				}
				results[page-firstPage] = env.Results
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return results, nil
}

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
