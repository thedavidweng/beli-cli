package app

import (
	"context"

	"github.com/thedavidweng/beli-cli/internal/beli"
)

// FetchProfileStats aggregates per-user stats from independent endpoints.
// Individual endpoint failures are tolerated: the corresponding field keeps
// its zero value (partial-error behavior preserved from the CLI layer).
func FetchProfileStats(ctx context.Context, client *beli.Client, uid string, year int) beli.ProfileStats {
	stats := beli.ProfileStats{UserID: uid}
	RunFanout(
		func() { stats.AppRank, _ = client.GetAppRank(ctx, uid) },
		func() { stats.RankedThisYear, _ = client.GetCountRankedThisYear(ctx, uid, year) },
		func() { stats.Streak, _ = client.GetStreak(ctx, uid) },
		func() { stats.ScoreAverage, _ = client.GetScoreAverage(ctx, uid) },
		func() { stats.FollowersCount, _ = client.GetFollowCount(ctx, uid, "followers") },
		func() { stats.FollowingCount, _ = client.GetFollowCount(ctx, uid, "following") },
		func() { stats.InvitesRemaining, _ = client.GetInvitesRemaining(ctx, uid) },
		func() { stats.ReferralLink, _ = client.GetReferralLink(ctx) },
		func() { stats.UnreadNotifCount, _ = client.GetUnreadNotificationCount(ctx, uid) },
	)
	return stats
}

// FetchReferrals fetches referral data from its two independent endpoints in
// parallel, preserving the referral link error before the invite count error.
func FetchReferrals(ctx context.Context, client *beli.Client, uid string) (link string, remaining int, err error) {
	var linkErr, remainingErr error
	RunFanout(
		func() { link, linkErr = client.GetReferralLink(ctx) },
		func() { remaining, remainingErr = client.GetInvitesRemaining(ctx, uid) },
	)
	if linkErr != nil {
		return "", 0, linkErr
	}
	if remainingErr != nil {
		return "", 0, remainingErr
	}
	return link, remaining, nil
}
