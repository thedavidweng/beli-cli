package beli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxPooledJSONResponseBuffer = 64 * 1024

type readAdmissionMode int

const (
	readAdmissionAuto readAdmissionMode = iota
	readAdmissionRequired
)

var (
	downloadBufferPool = sync.Pool{New: func() any {
		buf := make([]byte, 32*1024)
		return &buf
	}}
	jsonResponseBufferPool = sync.Pool{New: func() any {
		return new(bytes.Buffer)
	}}
)

func (c *Client) doJSON(ctx context.Context, method, fullURL string, reqBody any, withAuth bool, dst any) error {
	return c.doJSONWithAdmission(ctx, method, fullURL, reqBody, withAuth, dst, readAdmissionAuto)
}

func (c *Client) doPagedJSON(ctx context.Context, method, fullURL string, reqBody any, withAuth bool, dst any) error {
	return c.doJSONWithAdmission(ctx, method, fullURL, reqBody, withAuth, dst, readAdmissionRequired)
}

func (c *Client) doJSONWithAdmission(ctx context.Context, method, fullURL string, reqBody any, withAuth bool, dst any, admissionMode readAdmissionMode) error {
	var rawReq []byte
	if reqBody != nil {
		var err error
		rawReq, err = json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
	}

	useAdmission := method == http.MethodGet && (admissionMode == readAdmissionRequired || c.minInterval > 0)
	const maxAttempts = 4
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		var releaseAdmission func(admissionOutcome)
		if useAdmission {
			var err error
			releaseAdmission, err = c.readAdmission.acquire(ctx, c.minInterval)
			if err != nil {
				return err
			}
		} else if err := c.pace(ctx); err != nil {
			return err
		}
		outcome := admissionNeutral
		finish := func() {
			if releaseAdmission != nil {
				releaseAdmission(outcome)
			}
		}

		var token string
		if withAuth {
			var err error
			token, err = c.ensureAccessToken(ctx)
			if err != nil {
				finish()
				return err
			}
		}

		req, err := c.newJSONRequest(ctx, method, fullURL, rawReq, token)
		if err != nil {
			finish()
			return err
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			finish()
			return err
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			snippet := readResponseSnippet(resp.Body)
			_ = resp.Body.Close()
			outcome = admissionThrottled
			finish()
			if attempt < maxAttempts {
				if err := waitForRetry(ctx, resp.Header.Get("Retry-After"), attempt); err != nil {
					return err
				}
				continue
			}
			return &APIError{StatusCode: resp.StatusCode, Body: snippet}
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			snippet := readResponseSnippet(resp.Body)
			_ = resp.Body.Close()
			finish()
			return &APIError{StatusCode: resp.StatusCode, Body: snippet}
		}

		outcome = admissionSuccess
		if dst != nil {
			err := json.NewDecoder(resp.Body).Decode(dst)
			_ = resp.Body.Close()
			finish()
			if err != nil && !errors.Is(err, io.EOF) {
				return fmt.Errorf("decode response from %s: %w", fullURL, err)
			}
		} else {
			_, copyErr := io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			finish()
			if copyErr != nil {
				return fmt.Errorf("discard response body: %w", copyErr)
			}
		}
		return nil
	}
	return errors.New("request exceeded retry limit")
}

func (c *Client) newJSONRequest(ctx context.Context, method, fullURL string, rawReq []byte, token string) (*http.Request, error) {
	var reader io.Reader
	if rawReq != nil {
		reader = bytes.NewReader(rawReq)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, reader)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	// Beli rejects requests without a browser-like User-Agent and Origin header with HTTP 403.
	c.applyDefaultHeaders(req, token)
	if rawReq != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

func (c *Client) applyDefaultHeaders(req *http.Request, token string) {
	req.Header.Set("Origin", c.origin)
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
}

func acquireJSONResponseBuffer() *bytes.Buffer {
	if buf, ok := jsonResponseBufferPool.Get().(*bytes.Buffer); ok {
		return buf
	}
	return new(bytes.Buffer)
}

func acquireDownloadBuffer() *[]byte {
	if buf, ok := downloadBufferPool.Get().(*[]byte); ok {
		return buf
	}
	buf := make([]byte, 32*1024)
	return &buf
}

func releaseJSONResponseBuffer(buf *bytes.Buffer) {
	buf.Reset()
	if buf.Cap() <= maxPooledJSONResponseBuffer {
		jsonResponseBufferPool.Put(buf)
	}
}

func readResponseSnippet(body io.Reader) string {
	buf := acquireJSONResponseBuffer()
	buf.Reset()
	_, _ = io.Copy(buf, io.LimitReader(body, 301))
	snippet := strings.TrimSpace(buf.String())
	releaseJSONResponseBuffer(buf)
	if len(snippet) > 300 {
		snippet = snippet[:300]
	}
	return snippet
}

func waitForRetry(ctx context.Context, retryAfter string, attempt int) error {
	delay := retryDelay(retryAfter, attempt)
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func retryDelay(retryAfter string, attempt int) time.Duration {
	if secs, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	return time.Duration(attempt*2) * time.Second
}
