package beli

import (
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
)

func (c *Client) GetBookmarkStatus(ctx context.Context, userID string, businessID int) (any, error) {
	u := fmt.Sprintf("%s/api/bookmark-status/%s/%d/", c.apiBase, url.PathEscape(userID), businessID)
	return c.getAny(ctx, u)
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
	u := fmt.Sprintf("%s/api/mutual-bookmarks/%s,%s/", c.apiBase, url.PathEscape(userID1), url.PathEscape(userID2))
	return c.getAny(ctx, u)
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
	body := map[string]any{
		"user":       userID,
		"business":   businessID,
		"field_name": "NOTES",
		"value":      text,
	}
	return c.doAny(ctx, http.MethodPost, c.apiBase+"/api/data-user-business-text-new/", body)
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
	var out any
	endpoint := c.apiBase + "/api/user-business-photo/"
	err := c.doRequest(ctx, http.MethodPost, endpoint, true, readAdmissionAuto, func(reqCtx context.Context, token string) (*http.Request, error) {
		req, err := newStreamingPhotoUploadRequest(reqCtx, endpoint, userID, businessID, filePath, description, favoriteDish)
		if err != nil {
			return nil, err
		}
		c.applyDefaultHeaders(req, token)
		return req, nil
	}, &out)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func newStreamingPhotoUploadRequest(ctx context.Context, endpoint, userID string, businessID int, filePath, description string, favoriteDish bool) (*http.Request, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("open photo: %w", err)
	}

	pipeReader, pipeWriter := io.Pipe()
	writer := multipart.NewWriter(pipeWriter)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, pipeReader)
	if err != nil {
		_ = pipeReader.Close()
		_ = pipeWriter.Close()
		_ = file.Close()
		return nil, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	go func() {
		writeErr := writePhotoMultipart(writer, file, filepath.Base(filePath), userID, businessID, description, favoriteDish)
		if writeErr == nil {
			writeErr = writer.Close()
		}
		if closeErr := file.Close(); writeErr == nil {
			writeErr = closeErr
		}
		_ = pipeWriter.CloseWithError(writeErr)
	}()
	return req, nil
}

func writePhotoMultipart(writer *multipart.Writer, file io.Reader, filename, userID string, businessID int, description string, favoriteDish bool) error {
	part, err := writer.CreateFormFile("image", filename)
	if err != nil {
		return err
	}
	buf := acquireDownloadBuffer()
	_, copyErr := io.CopyBuffer(part, file, *buf)
	downloadBufferPool.Put(buf)
	if copyErr != nil {
		return copyErr
	}
	if err := writer.WriteField("user", userID); err != nil {
		return err
	}
	if err := writer.WriteField("business", strconv.Itoa(businessID)); err != nil {
		return err
	}
	if description != "" {
		if err := writer.WriteField("description", description); err != nil {
			return err
		}
	}
	if favoriteDish {
		if err := writer.WriteField("favorite_dish", "true"); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) GetUserGuides(ctx context.Context, userID string) (any, error) {
	u := fmt.Sprintf("%s/api/user-guide/?user_id=%s&%s", c.apiBase, url.QueryEscape(userID), guideQueryFlags)
	return c.getAny(ctx, u)
}

func (c *Client) GetUserGuideItems(ctx context.Context, userID string) (any, error) {
	u := fmt.Sprintf("%s/api/user-guide-items/?user_id=%s&%s", c.apiBase, url.QueryEscape(userID), guideQueryFlags)
	return c.getAny(ctx, u)
}

func (c *Client) GetUserGuideDetail(ctx context.Context, viewerID string, listID int) (any, error) {
	u := fmt.Sprintf("%s/api/user-guide-list-view/?list_id=%d&viewer=%s&check_user_access=false&playlists_v2=true&vguides=true&supports_nonranked_in_guides=true&%s",
		c.apiBase, listID, url.QueryEscape(viewerID), guideQueryFlags)
	return c.getAny(ctx, u)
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
	return c.doAny(ctx, http.MethodPost, u, body)
}

func (c *Client) AddGuideItem(ctx context.Context, userID string, guideID, businessID int, note string) (any, error) {
	u := fmt.Sprintf("%s/api/user-guide-items/?playlists_v2=true&vguides=true&%s", c.apiBase, guideQueryFlags)
	body := map[string]any{"user": userID, "guide": guideID, "business": businessID}
	if note != "" {
		body["note"] = note
	}
	return c.doAny(ctx, http.MethodPut, u, body)
}

func (c *Client) RemoveGuideItem(ctx context.Context, userID string, businessID int) error {
	u := fmt.Sprintf("%s/api/user-guide-items-close/?user=%s&business=%d&playlists_v2=true&vguides=true&%s",
		c.apiBase, url.QueryEscape(userID), businessID, guideQueryFlags)
	return c.doJSON(ctx, http.MethodGet, u, nil, true, nil)
}
