package beli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/thedavidweng/beli-cli/internal/auth"
)

const (
	DefaultOnboardBaseURL = "https://backoffice-service-onboarding-t57o3dxfca-nn.a.run.app"
	DefaultAPIBaseURL     = "https://backoffice-service-t57o3dxfca-nn.a.run.app"
	DefaultOrigin         = "capacitor://localhost"
	DefaultUserAgent      = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148"
	DefaultMinInterval    = 400 * time.Millisecond
)

type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("beli api returned HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("beli api returned HTTP %d: %s", e.StatusCode, e.Body)
}

type ClientOptions struct {
	OnboardBaseURL string
	APIBaseURL     string
	Origin         string
	UserAgent      string
	MinInterval    time.Duration
	HTTPClient     *http.Client
	AccessToken    string
	RefreshToken   string
	OnTokenUpdate  func(access, refresh string)
}

type Client struct {
	onboardBase   string
	apiBase       string
	origin        string
	userAgent     string
	minInterval   time.Duration
	httpClient    *http.Client
	onTokenUpdate func(access, refresh string)

	mu            sync.Mutex
	accessToken   string
	accessExpiry  time.Time
	refreshToken  string
	lastRequest   time.Time
	refreshMu     sync.Mutex
	readAdmission *adaptiveAdmission
}

func NewClient(opts *ClientOptions) *Client {
	var cfg ClientOptions
	if opts != nil {
		cfg = *opts
	}
	if cfg.OnboardBaseURL == "" {
		cfg.OnboardBaseURL = DefaultOnboardBaseURL
	}
	if cfg.APIBaseURL == "" {
		cfg.APIBaseURL = DefaultAPIBaseURL
	}
	if cfg.Origin == "" {
		cfg.Origin = DefaultOrigin
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = DefaultUserAgent
	}
	if cfg.HTTPClient == nil {
		transport := http.DefaultTransport
		if base, ok := http.DefaultTransport.(*http.Transport); ok {
			cloned := base.Clone()
			cloned.MaxIdleConns = 32
			cloned.MaxIdleConnsPerHost = 16
			transport = cloned
		}
		cfg.HTTPClient = &http.Client{Transport: transport, Timeout: 30 * time.Second}
	}
	return &Client{
		onboardBase:   strings.TrimRight(cfg.OnboardBaseURL, "/"),
		apiBase:       strings.TrimRight(cfg.APIBaseURL, "/"),
		origin:        cfg.Origin,
		userAgent:     cfg.UserAgent,
		minInterval:   cfg.MinInterval,
		httpClient:    cfg.HTTPClient,
		onTokenUpdate: cfg.OnTokenUpdate,
		accessToken:   cfg.AccessToken,
		accessExpiry:  tokenExpiry(cfg.AccessToken),
		refreshToken:  cfg.RefreshToken,
		readAdmission: newAdaptiveAdmission(),
	}
}

func (c *Client) Tokens() TokenPair {
	c.mu.Lock()
	defer c.mu.Unlock()
	return TokenPair{Access: c.accessToken, Refresh: c.refreshToken}
}

func (c *Client) Login(ctx context.Context, identifier, password string) (TokenPair, error) {
	id := strings.TrimSpace(identifier)
	if id == "" || password == "" {
		return TokenPair{}, errors.New("identifier and password are required")
	}
	body := map[string]string{"password": password}
	if strings.Contains(id, "@") {
		body["email"] = id
	} else {
		body["phone_no"] = id
	}

	var pair TokenPair
	if err := c.doJSON(ctx, http.MethodPost, c.onboardBase+"/api/token/", body, false, &pair); err != nil {
		return TokenPair{}, err
	}
	if pair.Access == "" {
		return TokenPair{}, errors.New("login response missing access token")
	}

	c.mu.Lock()
	c.accessToken = pair.Access
	c.accessExpiry = tokenExpiry(pair.Access)
	c.refreshToken = pair.Refresh
	cb := c.onTokenUpdate
	c.mu.Unlock()

	if cb != nil {
		cb(pair.Access, pair.Refresh)
	}
	return pair, nil
}

func (c *Client) RefreshAccessToken(ctx context.Context) (string, error) {
	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()
	return c.refreshAccessToken(ctx)
}

func (c *Client) refreshAccessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	refresh := c.refreshToken
	c.mu.Unlock()

	if strings.TrimSpace(refresh) == "" {
		return "", errors.New("no refresh token available; run `beli auth login`")
	}
	var resp struct {
		Access  string `json:"access"`
		Refresh string `json:"refresh"`
	}
	err := c.doJSON(ctx, http.MethodPost, c.onboardBase+"/api/token/refresh/", map[string]string{"refresh": refresh}, false, &resp)
	if err != nil {
		return "", err
	}
	if resp.Access == "" {
		return "", errors.New("refresh response missing access token")
	}

	c.mu.Lock()
	c.accessToken = resp.Access
	c.accessExpiry = tokenExpiry(resp.Access)
	if resp.Refresh != "" {
		c.refreshToken = resp.Refresh
	}
	newRefresh := c.refreshToken
	cb := c.onTokenUpdate
	c.mu.Unlock()

	if cb != nil {
		cb(resp.Access, newRefresh)
	}
	return resp.Access, nil
}

func tokenExpiry(token string) time.Time {
	expiry, err := auth.JWTExpiry(token)
	if err != nil {
		return time.Time{}
	}
	return expiry
}

func accessTokenValid(expiry time.Time) bool {
	return !expiry.IsZero() && time.Now().Add(time.Minute).Before(expiry)
}

func (c *Client) ensureAccessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	access, expiry := c.accessToken, c.accessExpiry
	c.mu.Unlock()

	if accessTokenValid(expiry) {
		return access, nil
	}

	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()

	c.mu.Lock()
	access, expiry = c.accessToken, c.accessExpiry
	c.mu.Unlock()
	if accessTokenValid(expiry) {
		return access, nil
	}
	return c.refreshAccessToken(ctx)
}

func (c *Client) pace(ctx context.Context) error {
	if c.minInterval <= 0 {
		return nil
	}
	c.mu.Lock()
	wait := time.Until(c.lastRequest.Add(c.minInterval))
	if wait < 0 {
		wait = 0
	}
	c.lastRequest = time.Now().Add(wait)
	c.mu.Unlock()

	if wait == 0 {
		return nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *Client) GetLoggedIn(ctx context.Context) (*User, error) {
	var raw json.RawMessage
	if err := c.doJSON(ctx, http.MethodGet, c.onboardBase+"/api/user/logged-in/", nil, true, &raw); err != nil {
		return nil, err
	}
	var env struct {
		Results []User `json:"results"`
	}
	if err := json.Unmarshal(raw, &env); err == nil && len(env.Results) > 0 {
		return &env.Results[0], nil
	}
	var u User
	if err := json.Unmarshal(raw, &u); err != nil {
		return nil, fmt.Errorf("parse logged-in user: %w", err)
	}
	if u.ID == "" {
		return nil, errors.New("logged-in user response missing id")
	}
	return &u, nil
}

func (c *Client) GetUserScores(ctx context.Context, userID string) ([]Score, error) {
	u := fmt.Sprintf("%s/api/user-scores/%s/", c.apiBase, url.PathEscape(userID))
	var scores []Score
	if err := c.doJSON(ctx, http.MethodGet, u, nil, true, &scores); err != nil {
		return nil, err
	}
	return scores, nil
}

func (c *Client) GetRankings(ctx context.Context, userID, category string) ([]Ranking, error) {
	// Beli returns HTTP 405 if query params are reordered (category before user).
	u := fmt.Sprintf("%s/api/get-ranking/?user=%s&category=%s",
		c.apiBase, url.QueryEscape(userID), url.QueryEscape(category))

	return getResults[Ranking](ctx, c, u)
}

func (c *Client) GetBookmarks(ctx context.Context, userID, category string) ([]Bookmark, error) {
	u := fmt.Sprintf("%s/api/get-bookmark/?user=%s&category=%s",
		c.apiBase, url.QueryEscape(userID), url.QueryEscape(category))

	return getResults[Bookmark](ctx, c, u)
}

func (c *Client) GetUserPhotos(ctx context.Context, userID string) ([]Photo, error) {
	q := url.Values{}
	q.Set("user", userID)
	u := fmt.Sprintf("%s/api/user-business-photos/?%s", c.apiBase, q.Encode())

	return getResults[Photo](ctx, c, u)
}

func (c *Client) GetUserNotes(ctx context.Context, userID, fieldName string) ([]TextNote, error) {
	if fieldName == "" {
		fieldName = "NOTES"
	}
	q := url.Values{}
	q.Set("field__name", fieldName)
	q.Set("user", userID)
	firstURL := fmt.Sprintf("%s/api/datauserbusinesstext-sparse/?%s", c.apiBase, q.Encode())
	return getPaginatedResults[TextNote](ctx, c, firstURL)
}

func (c *Client) DownloadFile(ctx context.Context, rawURL, dstPath string) (bool, error) {
	if info, err := os.Stat(dstPath); err == nil && info.Size() > 0 {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return false, fmt.Errorf("create photo dir: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", c.userAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, &APIError{StatusCode: resp.StatusCode}
	}

	tmp := dstPath + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return false, err
	}
	buf := acquireDownloadBuffer()
	_, copyErr := io.CopyBuffer(f, resp.Body, *buf)
	downloadBufferPool.Put(buf)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return false, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return false, closeErr
	}
	if err := os.Rename(tmp, dstPath); err != nil {
		_ = os.Remove(tmp)
		return false, err
	}
	return true, nil
}
