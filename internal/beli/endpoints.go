package beli

import (
	"context"
	"net/http"
	"strings"
)

const guideQueryFlags = "supports_no_guide_category=true&supports_no_guide_city=true&supports_collab_guides=true&supports_ask_for_recs_guides=true&supports_ask_for_recs_guides_1=true&supports_ask_for_recs_guides_2=true"

type AddRankingRequest struct {
	Category                      string   `json:"category"`
	UserID                        string   `json:"user_id"`
	BusinessID                    int      `json:"business_id"`
	Value                         *float64 `json:"value,omitempty"`
	TaggedUsers                   []string `json:"tagged_users,omitempty"`
	VisitDates                    []string `json:"visit_dates,omitempty"`
	VisitDateOnRank               string   `json:"visit_date_on_rank,omitempty"`
	VersionSupportsMultiCategory  bool     `json:"version_supports_multi_category"`
	HasAccessMultiCategory        bool     `json:"has_access_multi_category"`
	SupportsFeaturedListChallenge bool     `json:"supports_featured_list_challenges"`
}

type AddRankingResult struct {
	Ranking   any `json:"ranking"`
	Processed any `json:"processed"`
	Share     any `json:"share"`
}

type ProfileStats struct {
	UserID           string `json:"user_id"`
	AppRank          int    `json:"app_rank"`
	RankedThisYear   int    `json:"ranked_this_year"`
	Streak           any    `json:"streak"`
	ScoreAverage     any    `json:"score_average"`
	FollowersCount   int    `json:"followers_count"`
	FollowingCount   int    `json:"following_count"`
	InvitesRemaining int    `json:"invites_remaining"`
	ReferralLink     string `json:"referral_link,omitempty"`
	UnreadNotifCount int    `json:"unread_notifications"`
}

func (c *Client) RawRequest(ctx context.Context, method, host, endpointPath string, reqBody any) (any, error) {
	base := c.apiBase
	if strings.EqualFold(host, "onboard") || strings.EqualFold(host, "onboarding") {
		base = c.onboardBase
	}
	if !strings.HasPrefix(endpointPath, "/") {
		endpointPath = "/" + endpointPath
	}
	var out any
	if err := c.doJSON(ctx, strings.ToUpper(method), base+endpointPath, reqBody, true, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) getAny(ctx context.Context, u string) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) doAny(ctx context.Context, method, u string, body any) (any, error) {
	var out any
	err := c.doJSON(ctx, method, u, body, true, &out)
	return out, err
}

type resultsEnvelope[T any] struct {
	Results []T `json:"results"`
}

func getResults[T any](ctx context.Context, c *Client, u string) ([]T, error) {
	var env resultsEnvelope[T]
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &env)
	return env.Results, err
}
