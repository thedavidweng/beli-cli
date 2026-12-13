package beli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func (c *Client) GetMember(ctx context.Context, query string) (any, error) {
	q := strings.TrimSpace(query)
	param := "username"
	if strings.Count(q, "-") == 4 && len(q) == 36 {
		param = "id"
	}
	u := fmt.Sprintf("%s/api/user/member/?%s=%s", c.apiBase, param, url.QueryEscape(q))
	return c.getAny(ctx, u)
}

func (c *Client) GetAppRank(ctx context.Context, userID string) (int, error) {
	var rank int
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/app-rank/%s/", c.apiBase, url.PathEscape(userID)), nil, true, &rank)
	return rank, err
}

func (c *Client) GetStreak(ctx context.Context, userID string) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/user/streak/?user=%s", c.apiBase, url.QueryEscape(userID)))
}

func (c *Client) GetCountRankedThisYear(ctx context.Context, userID string, year int) (int, error) {
	u := fmt.Sprintf("%s/api/count-ranked-this-year/%s/", c.apiBase, url.PathEscape(userID))
	if year > 0 {
		u += fmt.Sprintf("?year=%d", year)
	}
	var count int
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &count)
	return count, err
}

func (c *Client) GetScoreAverage(ctx context.Context, userID string) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/score-average/%s/ALL/", c.apiBase, url.PathEscape(userID)))
}

func (c *Client) GetInvitesRemaining(ctx context.Context, userID string) (int, error) {
	var count int
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/invites-remaining/%s/", c.apiBase, url.PathEscape(userID)), nil, true, &count)
	return count, err
}

func (c *Client) GetReferralLink(ctx context.Context) (string, error) {
	var resp struct {
		ReferralLink string `json:"referral_link"`
	}
	err := c.doJSON(ctx, http.MethodGet, c.apiBase+"/api/user/user-referral-link/", nil, true, &resp)
	return resp.ReferralLink, err
}

func (c *Client) GetUserSettings(ctx context.Context, userID string) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/user-setting/?user=%s", c.apiBase, url.QueryEscape(userID)))
}

func (c *Client) SetUserSetting(ctx context.Context, userID, fieldName string, value any) (any, error) {
	body := map[string]any{"user": userID, "field_name": fieldName, "value": value}
	return c.doAny(ctx, http.MethodPost, c.apiBase+"/api/user-setting/", body)
}

func (c *Client) GetPublishedLists(ctx context.Context, userID string) (any, error) {
	u := c.apiBase + "/api/published-list/"
	if strings.TrimSpace(userID) != "" {
		u = fmt.Sprintf("%s/api/published-list/%s/", c.apiBase, url.PathEscape(userID))
	}
	return c.getAny(ctx, u)
}

func (c *Client) GetPublishedListCities(ctx context.Context) ([]string, error) {
	var out []string
	err := c.doJSON(ctx, http.MethodGet, c.apiBase+"/api/published-list-cities/", nil, true, &out)
	return out, err
}

func (c *Client) GetShortList(ctx context.Context, userID string) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/short-list/%s/", c.apiBase, url.PathEscape(userID)))
}

func (c *Client) GetChallenges(ctx context.Context, userID string) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/my-featured-list-challenges/%s/", c.apiBase, url.PathEscape(userID)))
}
