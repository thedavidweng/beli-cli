package beli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func (c *Client) SearchApp(ctx context.Context, term, city string) (any, error) {
	u := fmt.Sprintf("%s/api/search-app/?term=%s", c.apiBase, url.QueryEscape(term))
	if strings.TrimSpace(city) != "" {
		u += "&city=" + url.QueryEscape(city)
	}
	return c.getAny(ctx, u)
}

func (c *Client) GetAllCities(ctx context.Context) ([]string, error) {
	return getPaginatedResults[string](ctx, c, c.apiBase+"/api/all-cities/")
}

func (c *Client) GetTopCities(ctx context.Context) ([]string, error) {
	var resp []string
	err := c.doJSON(ctx, http.MethodGet, c.apiBase+"/api/top-cities/", nil, true, &resp)
	return resp, err
}

func (c *Client) GetAllCuisines(ctx context.Context) ([]string, error) {
	var resp struct {
		Results []struct {
			Value string `json:"value"`
		} `json:"results"`
	}
	if err := c.doJSON(ctx, http.MethodGet, c.apiBase+"/api/cuisine/all-cuisines/", nil, true, &resp); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(resp.Results))
	for _, item := range resp.Results {
		if item.Value != "" {
			out = append(out, item.Value)
		}
	}
	return out, nil
}

func (c *Client) GetTrending(ctx context.Context, userID, category string) ([]Business, error) {
	u := fmt.Sprintf("%s/api/trending/%s/?category=%s", c.apiBase, url.PathEscape(userID), url.QueryEscape(category))
	var out []Business
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetPopularInCity(ctx context.Context, userID, city, category string) (any, error) {
	u := fmt.Sprintf("%s/api/popular-in-city/%s/%s/?category=%s",
		c.apiBase, url.PathEscape(userID), url.PathEscape(city), url.QueryEscape(category))
	return c.getAny(ctx, u)
}

func (c *Client) GetPlacesLikeThis(ctx context.Context, userID string, businessID int, category string, limit int) (any, error) {
	if limit <= 0 {
		limit = 5
	}
	u := fmt.Sprintf("%s/api/places-like-this/%s/%d/?category=%s&limit=%d",
		c.apiBase, url.PathEscape(userID), businessID, url.QueryEscape(category), limit)
	return c.getAny(ctx, u)
}

func (c *Client) GetFilterConfigs(ctx context.Context) (any, error) {
	return c.getAny(ctx, c.apiBase+"/api/filter-configs/")
}

func (c *Client) GetBusinessCountRated(ctx context.Context, businessID int) (int, error) {
	var resp struct {
		Count int `json:"count"`
	}
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/business-count-rated/%d/", c.apiBase, businessID), nil, true, &resp)
	return resp.Count, err
}

func (c *Client) GetBusinessHistogram(ctx context.Context, businessID int) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/business-histogram-data/%d/", c.apiBase, businessID))
}

func (c *Client) GetBusinessFriendText(ctx context.Context, userID string, businessID int) (any, error) {
	u := fmt.Sprintf("%s/api/business-friend-text/%s/%d/", c.apiBase, url.PathEscape(userID), businessID)
	return c.getAny(ctx, u)
}

func (c *Client) GetFriendsBookmarked(ctx context.Context, userID string, businessID int) (any, error) {
	u := fmt.Sprintf("%s/api/friends-bookmarked/%s/%d/", c.apiBase, url.PathEscape(userID), businessID)
	return c.getAny(ctx, u)
}

func (c *Client) GetBusinessDishes(ctx context.Context, businessID int) (any, error) {
	u := fmt.Sprintf("%s/api/dish-rec/?business=%d&menu_vibes=true", c.apiBase, businessID)
	return c.getAny(ctx, u)
}

func (c *Client) GetMemberPhotos(ctx context.Context, businessID, page, pageSize int, search string) (any, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	u := fmt.Sprintf("%s/api/members-business-photo/%d/?menu_vibes=true&page=%d&page_size=%d",
		c.apiBase, businessID, page, pageSize)
	if strings.TrimSpace(search) != "" {
		u += "&search=" + url.QueryEscape(strings.TrimSpace(search))
	}
	return c.getAny(ctx, u)
}

func (c *Client) GetFollowingPhotos(ctx context.Context, userID string, businessID int) (any, error) {
	u := fmt.Sprintf("%s/api/following-business-photo/%s/%d/", c.apiBase, url.PathEscape(userID), businessID)
	return c.getAny(ctx, u)
}

func (c *Client) GetVisitDates(ctx context.Context, userID string, businessID int) ([]string, error) {
	var resp struct {
		VisitDates []string `json:"visit_dates"`
	}
	u := fmt.Sprintf("%s/api/visit-dates-on-business/%s/%d/?reversed=true", c.apiBase, url.PathEscape(userID), businessID)
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &resp)
	return resp.VisitDates, err
}

func (c *Client) AddVisitDate(ctx context.Context, userID string, businessID int, date string) (any, error) {
	body := map[string]any{"user": userID, "business": businessID, "visit_date": date}
	return c.doAny(ctx, http.MethodPost, c.apiBase+"/api/visit-dates-on-business/?reversed=true", body)
}

func (c *Client) GetTaggedUsers(ctx context.Context, userID string, businessID int) (any, error) {
	u := fmt.Sprintf("%s/api/tagged-users-on-business/%s/%d/", c.apiBase, url.PathEscape(userID), businessID)
	return c.getAny(ctx, u)
}

func (c *Client) GetRecScore(ctx context.Context, userID string, businessID int, category string) (any, error) {
	u := fmt.Sprintf("%s/api/rec-score/?user=%s&business=%d", c.apiBase, url.QueryEscape(userID), businessID)
	if category != "" {
		u += "&category=" + url.QueryEscape(category)
	}
	return c.getAny(ctx, u)
}

func (c *Client) GetBusinessLink(ctx context.Context, businessID int) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/business-link/?business=%d", c.apiBase, businessID))
}
