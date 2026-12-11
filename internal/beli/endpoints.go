package beli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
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

func (c *Client) GetMember(ctx context.Context, query string) (any, error) {
	q := strings.TrimSpace(query)
	param := "username"
	if strings.Count(q, "-") == 4 && len(q) == 36 {
		param = "id"
	}
	u := fmt.Sprintf("%s/api/user/member/?%s=%s", c.apiBase, param, url.QueryEscape(q))
	var out any
	if err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) GetAppRank(ctx context.Context, userID string) (int, error) {
	var rank int
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/app-rank/%s/", c.apiBase, url.PathEscape(userID)), nil, true, &rank)
	return rank, err
}

func (c *Client) GetStreak(ctx context.Context, userID string) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/user/streak/?user=%s", c.apiBase, url.QueryEscape(userID)), nil, true, &out)
	return out, err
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
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/score-average/%s/ALL/", c.apiBase, url.PathEscape(userID)), nil, true, &out)
	return out, err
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
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/user-setting/?user=%s", c.apiBase, url.QueryEscape(userID)), nil, true, &out)
	return out, err
}

func (c *Client) SetUserSetting(ctx context.Context, userID, fieldName string, value any) (any, error) {
	var out any
	body := map[string]any{"user": userID, "field_name": fieldName, "value": value}
	err := c.doJSON(ctx, http.MethodPost, c.apiBase+"/api/user-setting/", body, true, &out)
	return out, err
}

func (c *Client) SearchApp(ctx context.Context, term, city string) (any, error) {
	u := fmt.Sprintf("%s/api/search-app/?term=%s", c.apiBase, url.QueryEscape(term))
	if strings.TrimSpace(city) != "" {
		u += "&city=" + url.QueryEscape(city)
	}
	var out any
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetAllCities(ctx context.Context) ([]string, error) {
	var resp struct {
		Results []string `json:"results"`
	}
	err := c.doJSON(ctx, http.MethodGet, c.apiBase+"/api/all-cities/", nil, true, &resp)
	return resp.Results, err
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
	var out any
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetPlacesLikeThis(ctx context.Context, userID string, businessID int, category string, limit int) (any, error) {
	if limit <= 0 {
		limit = 5
	}
	u := fmt.Sprintf("%s/api/places-like-this/%s/%d/?category=%s&limit=%d",
		c.apiBase, url.PathEscape(userID), businessID, url.QueryEscape(category), limit)
	var out any
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetFilterConfigs(ctx context.Context) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, c.apiBase+"/api/filter-configs/", nil, true, &out)
	return out, err
}

func (c *Client) GetBusinessCountRated(ctx context.Context, businessID int) (int, error) {
	var resp struct {
		Count int `json:"count"`
	}
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/business-count-rated/%d/", c.apiBase, businessID), nil, true, &resp)
	return resp.Count, err
}

func (c *Client) GetBusinessHistogram(ctx context.Context, businessID int) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/business-histogram-data/%d/", c.apiBase, businessID), nil, true, &out)
	return out, err
}

func (c *Client) GetBusinessFriendText(ctx context.Context, userID string, businessID int) (any, error) {
	var out any
	u := fmt.Sprintf("%s/api/business-friend-text/%s/%d/", c.apiBase, url.PathEscape(userID), businessID)
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetFriendsBookmarked(ctx context.Context, userID string, businessID int) (any, error) {
	var out any
	u := fmt.Sprintf("%s/api/friends-bookmarked/%s/%d/", c.apiBase, url.PathEscape(userID), businessID)
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetBusinessDishes(ctx context.Context, businessID int) (any, error) {
	var out any
	u := fmt.Sprintf("%s/api/dish-rec/?business=%d&menu_vibes=true", c.apiBase, businessID)
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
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
	var out any
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetFollowingPhotos(ctx context.Context, userID string, businessID int) (any, error) {
	var out any
	u := fmt.Sprintf("%s/api/following-business-photo/%s/%d/", c.apiBase, url.PathEscape(userID), businessID)
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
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
	var out any
	body := map[string]any{"user": userID, "business": businessID, "visit_date": date}
	err := c.doJSON(ctx, http.MethodPost, c.apiBase+"/api/visit-dates-on-business/?reversed=true", body, true, &out)
	return out, err
}

func (c *Client) GetTaggedUsers(ctx context.Context, userID string, businessID int) (any, error) {
	var out any
	u := fmt.Sprintf("%s/api/tagged-users-on-business/%s/%d/", c.apiBase, url.PathEscape(userID), businessID)
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetRecScore(ctx context.Context, userID string, businessID int, category string) (any, error) {
	u := fmt.Sprintf("%s/api/rec-score/?user=%s&business=%d", c.apiBase, url.QueryEscape(userID), businessID)
	if category != "" {
		u += "&category=" + url.QueryEscape(category)
	}
	var out any
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetBusinessLink(ctx context.Context, businessID int) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/business-link/?business=%d", c.apiBase, businessID), nil, true, &out)
	return out, err
}

func (c *Client) GetBookmarkStatus(ctx context.Context, userID string, businessID int) (any, error) {
	var out any
	u := fmt.Sprintf("%s/api/bookmark-status/%s/%d/", c.apiBase, url.PathEscape(userID), businessID)
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) AddBookmark(ctx context.Context, userID string, businessID int, category string) error {
	body := map[string]any{"user_id": userID, "business_id": businessID}
	if category != "" {
		body["category"] = category
	}
	return c.doJSON(ctx, http.MethodPost, c.apiBase+"/api/add-bookmark/", body, true, nil)
}

func (c *Client) RemoveBookmark(ctx context.Context, userID string, businessID int, category string) error {
	body := map[string]any{"user_id": userID, "business_id": businessID}
	if category != "" {
		body["category"] = category
	}
	return c.doJSON(ctx, http.MethodPut, c.apiBase+"/api/remove-bookmark/?supports_guide_item_cleanup=true", body, true, nil)
}

func (c *Client) GetMutualBookmarks(ctx context.Context, userID1, userID2 string) (any, error) {
	var out any
	u := fmt.Sprintf("%s/api/mutual-bookmarks/%s,%s/", c.apiBase, url.PathEscape(userID1), url.PathEscape(userID2))
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) AddRanking(ctx context.Context, req *AddRankingRequest) (*AddRankingResult, error) {
	var step1, step2, step3 any
	if err := c.doJSON(ctx, http.MethodPost, c.apiBase+"/api/add-ranking/?playlists_v2=true", req, true, &step1); err != nil {
		return nil, err
	}
	_ = c.doJSON(ctx, http.MethodPost, c.apiBase+"/api/process-add-ranking/", req, true, &step2)
	_ = c.doJSON(ctx, http.MethodPost, c.apiBase+"/api/check-share-post-rank/?supports_multiple_featured_list_challenges=true", req, true, &step3)
	return &AddRankingResult{Ranking: step1, Processed: step2, Share: step3}, nil
}

func (c *Client) DeleteRanking(ctx context.Context, userID string, businessID int) error {
	u := fmt.Sprintf("%s/api/delete-ranking/%s/%d/?playlists_v2=true&supports_guide_item_cleanup=true",
		c.apiBase, url.PathEscape(userID), businessID)
	return c.doJSON(ctx, http.MethodPut, u, map[string]any{}, true, nil)
}

func (c *Client) SetUserNote(ctx context.Context, userID string, businessID int, text string) (any, error) {
	var out any
	body := map[string]any{
		"user":       userID,
		"business":   businessID,
		"field_name": "NOTES",
		"value":      text,
	}
	err := c.doJSON(ctx, http.MethodPost, c.apiBase+"/api/data-user-business-text-new/", body, true, &out)
	return out, err
}

func (c *Client) DeleteUserNote(ctx context.Context, userID string, businessID int) error {
	u := fmt.Sprintf("%s/api/closedatauserbusinesstext/?field_name=NOTES&user=%s&business=%d",
		c.apiBase, url.QueryEscape(userID), businessID)
	return c.doJSON(ctx, http.MethodGet, u, nil, true, nil)
}

func (c *Client) LikePhoto(ctx context.Context, userID string, photoID int) error {
	return c.doJSON(ctx, http.MethodPost, c.apiBase+"/api/like-photo/", map[string]any{"user": userID, "photo": photoID}, true, nil)
}

func (c *Client) UnlikePhoto(ctx context.Context, userID string, photoID int) error {
	return c.doJSON(ctx, http.MethodPost, c.apiBase+"/api/unlike-photo/", map[string]any{"user": userID, "photo": photoID}, true, nil)
}

func (c *Client) UploadPhoto(ctx context.Context, userID string, businessID int, filePath, description string, favoriteDish bool) (any, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("open photo: %w", err)
	}
	defer func() { _ = f.Close() }()

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("image", filepath.Base(filePath))
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(part, f); err != nil {
		return nil, err
	}
	_ = writer.WriteField("user", userID)
	_ = writer.WriteField("business", strconv.Itoa(businessID))
	if description != "" {
		_ = writer.WriteField("description", description)
	}
	if favoriteDish {
		_ = writer.WriteField("favorite_dish", "true")
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}

	if err := c.pace(ctx); err != nil {
		return nil, err
	}
	token, err := c.ensureAccessToken(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiBase+"/api/user-business-photo/", &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Origin", c.origin)
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	raw, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if readErr != nil {
		return nil, readErr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &APIError{StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(raw))}
	}
	var out any
	if len(bytes.TrimSpace(raw)) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out, nil
}

func (c *Client) GetUserGuides(ctx context.Context, userID string) (any, error) {
	u := fmt.Sprintf("%s/api/user-guide/?user_id=%s&%s", c.apiBase, url.QueryEscape(userID), guideQueryFlags)
	var out any
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetUserGuideItems(ctx context.Context, userID string) (any, error) {
	u := fmt.Sprintf("%s/api/user-guide-items/?user_id=%s&%s", c.apiBase, url.QueryEscape(userID), guideQueryFlags)
	var out any
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetUserGuideDetail(ctx context.Context, viewerID string, listID int) (any, error) {
	u := fmt.Sprintf("%s/api/user-guide-list-view/?list_id=%d&viewer=%s&check_user_access=false&playlists_v2=true&vguides=true&supports_nonranked_in_guides=true&%s",
		c.apiBase, listID, url.QueryEscape(viewerID), guideQueryFlags)
	var out any
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) CreateUserGuide(ctx context.Context, userID, name, description, city, category string) (any, error) {
	u := fmt.Sprintf("%s/api/user-guide/?%s", c.apiBase, guideQueryFlags)
	body := map[string]any{"author": userID, "name": name}
	if description != "" {
		body["description"] = description
	}
	if city != "" {
		body["city"] = city
	}
	if category != "" {
		body["category"] = category
	}
	var out any
	err := c.doJSON(ctx, http.MethodPost, u, body, true, &out)
	return out, err
}

func (c *Client) AddGuideItem(ctx context.Context, userID string, guideID, businessID int, note string) (any, error) {
	u := fmt.Sprintf("%s/api/user-guide-items/?playlists_v2=true&vguides=true&%s", c.apiBase, guideQueryFlags)
	body := map[string]any{"user": userID, "guide": guideID, "business": businessID}
	if note != "" {
		body["note"] = note
	}
	var out any
	err := c.doJSON(ctx, http.MethodPut, u, body, true, &out)
	return out, err
}

func (c *Client) RemoveGuideItem(ctx context.Context, userID string, businessID int) error {
	u := fmt.Sprintf("%s/api/user-guide-items-close/?user=%s&business=%d&playlists_v2=true&vguides=true&%s",
		c.apiBase, url.QueryEscape(userID), businessID, guideQueryFlags)
	return c.doJSON(ctx, http.MethodGet, u, nil, true, nil)
}

func (c *Client) GetPublishedLists(ctx context.Context, userID string) (any, error) {
	u := c.apiBase + "/api/published-list/"
	if strings.TrimSpace(userID) != "" {
		u = fmt.Sprintf("%s/api/published-list/%s/", c.apiBase, url.PathEscape(userID))
	}
	var out any
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetPublishedListCities(ctx context.Context) ([]string, error) {
	var out []string
	err := c.doJSON(ctx, http.MethodGet, c.apiBase+"/api/published-list-cities/", nil, true, &out)
	return out, err
}

func (c *Client) GetShortList(ctx context.Context, userID string) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/short-list/%s/", c.apiBase, url.PathEscape(userID)), nil, true, &out)
	return out, err
}

func (c *Client) GetChallenges(ctx context.Context, userID string) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/my-featured-list-challenges/%s/", c.apiBase, url.PathEscape(userID)), nil, true, &out)
	return out, err
}

func (c *Client) GetFollowCount(ctx context.Context, userID, direction string) (int, error) {
	var count int
	u := fmt.Sprintf("%s/api/follow-count/%s/%s/", c.apiBase, url.PathEscape(userID), url.PathEscape(direction))
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &count)
	return count, err
}

func (c *Client) GetFollowers(ctx context.Context, userID string) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/followers/%s/?include_followed=true", c.apiBase, url.PathEscape(userID)), nil, true, &out)
	return out, err
}

func (c *Client) GetFollowing(ctx context.Context, userID string) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/following/%s/?include_followed=true", c.apiBase, url.PathEscape(userID)), nil, true, &out)
	return out, err
}

func (c *Client) GetFollowRequests(ctx context.Context, userID string) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/follow-requests/%s/", c.apiBase, url.PathEscape(userID)), nil, true, &out)
	return out, err
}

func (c *Client) SearchUsers(ctx context.Context, userID, query string) (any, error) {
	var out any
	u := fmt.Sprintf("%s/api/user/search/%s/%s/", c.apiBase, url.PathEscape(userID), url.PathEscape(query))
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetLeaderboard(ctx context.Context, userID string) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/leaderboard/%s/RANK/all_members/", c.apiBase, url.PathEscape(userID)), nil, true, &out)
	return out, err
}

func (c *Client) GetAffinity(ctx context.Context, userID1, userID2 string) (any, error) {
	var out any
	u := fmt.Sprintf("%s/api/corr/%s/%s/", c.apiBase, url.PathEscape(userID1), url.PathEscape(userID2))
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetSharedMeals(ctx context.Context, userID1, userID2 string) (any, error) {
	var out any
	u := fmt.Sprintf("%s/api/shared-meals/%s/%s/", c.apiBase, url.PathEscape(userID1), url.PathEscape(userID2))
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) FollowUser(ctx context.Context, followerID, followedID string) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodPost, c.apiBase+"/api/follow/", map[string]string{"follower": followerID, "followed": followedID}, true, &out)
	return out, err
}

func (c *Client) UnfollowUser(ctx context.Context, followEdgeID int, unfollowDT string) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodPut, fmt.Sprintf("%s/api/follow/%d/", c.apiBase, followEdgeID), map[string]string{"unfollow_dt": unfollowDT}, true, &out)
	return out, err
}

func (c *Client) GetFollowingAggFeed(ctx context.Context, userID, category string) (any, error) {
	var out any
	u := fmt.Sprintf("%s/api/agg-following-new/%s/?category=%s", c.apiBase, url.PathEscape(userID), url.QueryEscape(category))
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetProfileFeed(ctx context.Context, userID string) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/profile-newsfeed-data/%s/", c.apiBase, url.PathEscape(userID)), nil, true, &out)
	return out, err
}

func (c *Client) GetYourFeed(ctx context.Context, userID string) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/your-newsfeed-data/%s/", c.apiBase, url.PathEscape(userID)), nil, true, &out)
	return out, err
}

func (c *Client) GetFeedItemData(ctx context.Context, userID string, businessID int) (any, error) {
	u := fmt.Sprintf("%s/api/feed-item-data/?user_id=%s&business_id=%d&load_photos=true&load_notes=true&load_comments_count=true&load_likes=true&load_tags=true",
		c.apiBase, url.QueryEscape(userID), businessID)
	var out any
	err := c.doJSON(ctx, http.MethodGet, u, nil, true, &out)
	return out, err
}

func (c *Client) GetNotifications(ctx context.Context, userID string) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/app-notification/%s/", c.apiBase, url.PathEscape(userID)), nil, true, &out)
	return out, err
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
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/business-res-booked-list/?user=%s", c.apiBase, url.QueryEscape(userID)), nil, true, &out)
	return out, err
}

func (c *Client) GetReservationPriority(ctx context.Context, userID string) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/res-priority-data/?user=%s", c.apiBase, url.QueryEscape(userID)), nil, true, &out)
	return out, err
}

func (c *Client) GetReservationPostings(ctx context.Context) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, c.apiBase+"/api/reservation-posting/", nil, true, &out)
	return out, err
}

func (c *Client) GetAvailableReservations(ctx context.Context, userID string) (any, error) {
	var out any
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/available-reservations/%s/", c.apiBase, url.PathEscape(userID)), nil, true, &out)
	return out, err
}
