package app

import (
	"context"

	"github.com/thedavidweng/beli-cli/internal/beli"
)

// FetchPlaceInfo aggregates full details for a business from independent
// endpoints, tolerating individual failures (zero values in the result map).
func FetchPlaceInfo(ctx context.Context, client *beli.Client, uid string, bizID int, category string) map[string]any {
	var countRated int
	var recScore, friendNotes, friendsBmk, dishes, bmkStatus, tagged any
	var visits []string
	RunFanout(
		func() { countRated, _ = client.GetBusinessCountRated(ctx, bizID) },
		func() { recScore, _ = client.GetRecScore(ctx, uid, bizID, category) },
		func() { friendNotes, _ = client.GetBusinessFriendText(ctx, uid, bizID) },
		func() { friendsBmk, _ = client.GetFriendsBookmarked(ctx, uid, bizID) },
		func() { dishes, _ = client.GetBusinessDishes(ctx, bizID) },
		func() { bmkStatus, _ = client.GetBookmarkStatus(ctx, uid, bizID) },
		func() { visits, _ = client.GetVisitDates(ctx, uid, bizID) },
		func() { tagged, _ = client.GetTaggedUsers(ctx, uid, bizID) },
	)
	return map[string]any{
		"business_id":        bizID,
		"count_rated":        countRated,
		"rec_score":          recScore,
		"bookmark_status":    bmkStatus,
		"visit_dates":        visits,
		"tagged_users":       tagged,
		"friend_notes":       friendNotes,
		"friends_bookmarked": friendsBmk,
		"recommended_dishes": dishes,
	}
}

// FetchPlaceScores aggregates rating count, histogram, and recommendation
// score for a business, tolerating individual endpoint failures.
func FetchPlaceScores(ctx context.Context, client *beli.Client, uid string, bizID int) map[string]any {
	var cnt int
	var hist, rec any
	RunFanout(
		func() { cnt, _ = client.GetBusinessCountRated(ctx, bizID) },
		func() { hist, _ = client.GetBusinessHistogram(ctx, bizID) },
		func() { rec, _ = client.GetRecScore(ctx, uid, bizID, "RES") },
	)
	return map[string]any{
		"business_id": bizID,
		"count_rated": cnt,
		"histogram":   hist,
		"rec_score":   rec,
	}
}
