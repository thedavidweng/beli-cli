package beli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

func (c *Client) GetFollowCount(ctx context.Context, userID, direction string) (int, error) {
	var count int
	u := fmt.Sprintf("%s/api/follow-count/%s/%s/", c.apiBase, url.PathEscape(userID), url.PathEscape(direction))
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &count)
	return count, err
}

func (c *Client) GetFollowers(ctx context.Context, userID string) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/followers/%s/?include_followed=true", c.apiBase, url.PathEscape(userID)))
}

func (c *Client) GetFollowing(ctx context.Context, userID string) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/following/%s/?include_followed=true", c.apiBase, url.PathEscape(userID)))
}

func (c *Client) GetFollowRequests(ctx context.Context, userID string) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/follow-requests/%s/", c.apiBase, url.PathEscape(userID)))
}

func (c *Client) SearchUsers(ctx context.Context, userID, query string) (any, error) {
	u := fmt.Sprintf("%s/api/user/search/%s/%s/", c.apiBase, url.PathEscape(userID), url.PathEscape(query))
	return c.getAny(ctx, u)
}

func (c *Client) GetLeaderboard(ctx context.Context, userID string) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/leaderboard/%s/RANK/all_members/", c.apiBase, url.PathEscape(userID)))
}

func (c *Client) GetAffinity(ctx context.Context, userID1, userID2 string) (any, error) {
	u := fmt.Sprintf("%s/api/corr/%s/%s/", c.apiBase, url.PathEscape(userID1), url.PathEscape(userID2))
	return c.getAny(ctx, u)
}

func (c *Client) GetSharedMeals(ctx context.Context, userID1, userID2 string) (any, error) {
	u := fmt.Sprintf("%s/api/shared-meals/%s/%s/", c.apiBase, url.PathEscape(userID1), url.PathEscape(userID2))
	return c.getAny(ctx, u)
}

func (c *Client) FollowUser(ctx context.Context, followerID, followedID string) (any, error) {
	return c.doAny(ctx, http.MethodPost, c.apiBase+"/api/follow/", map[string]string{"follower": followerID, "followed": followedID})
}

func (c *Client) UnfollowUser(ctx context.Context, followEdgeID int, unfollowDT string) (any, error) {
	return c.doAny(ctx, http.MethodPut, fmt.Sprintf("%s/api/follow/%d/", c.apiBase, followEdgeID), map[string]string{"unfollow_dt": unfollowDT})
}

func (c *Client) GetFollowingAggFeed(ctx context.Context, userID, category string) (any, error) {
	u := fmt.Sprintf("%s/api/agg-following-new/%s/?category=%s", c.apiBase, url.PathEscape(userID), url.QueryEscape(category))
	return c.getAny(ctx, u)
}

func (c *Client) GetProfileFeed(ctx context.Context, userID string) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/profile-newsfeed-data/%s/", c.apiBase, url.PathEscape(userID)))
}

func (c *Client) GetYourFeed(ctx context.Context, userID string) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/your-newsfeed-data/%s/", c.apiBase, url.PathEscape(userID)))
}

func (c *Client) GetFeedItemData(ctx context.Context, userID string, businessID int) (any, error) {
	u := fmt.Sprintf("%s/api/feed-item-data/?user_id=%s&business_id=%d&load_photos=true&load_notes=true&load_comments_count=true&load_likes=true&load_tags=true",
		c.apiBase, url.QueryEscape(userID), businessID)
	return c.getAny(ctx, u)
}

func (c *Client) GetNotifications(ctx context.Context, userID string) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/app-notification/%s/", c.apiBase, url.PathEscape(userID)))
}

func (c *Client) GetUnreadNotificationCount(ctx context.Context, userID string) (int, error) {
	var resp struct {
		Count int `json:"count"`
	}
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/count-app-notification-unread/?user=%s", c.apiBase, url.QueryEscape(userID)), nil, true, &resp)
	return resp.Count, err
}

func (c *Client) MarkNotificationsRead(ctx context.Context, userID string) error {
	return c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/mark-read/%s/", c.apiBase, url.PathEscape(userID)), nil, true, nil)
}

func (c *Client) GetBookedReservations(ctx context.Context, userID string) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/business-res-booked-list/?user=%s", c.apiBase, url.QueryEscape(userID)))
}

func (c *Client) GetReservationPriority(ctx context.Context, userID string) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/res-priority-data/?user=%s", c.apiBase, url.QueryEscape(userID)))
}

func (c *Client) GetReservationPostings(ctx context.Context) (any, error) {
	return c.getAny(ctx, c.apiBase+"/api/reservation-posting/")
}

func (c *Client) GetAvailableReservations(ctx context.Context, userID string) (any, error) {
	return c.getAny(ctx, fmt.Sprintf("%s/api/available-reservations/%s/", c.apiBase, url.PathEscape(userID)))
}
