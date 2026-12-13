package cli

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/beli"
	"github.com/thedavidweng/beli-cli/internal/safety"
)

func newProfileCmd(g *GlobalOptions) *cobra.Command {
	showFn := func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		client, _, err := g.authenticatedClient()
		if err != nil {
			return err
		}
		user, err := client.GetLoggedIn(ctx)
		if err != nil {
			return err
		}
		scores, err := client.GetUserScores(ctx, user.ID)
		if err != nil {
			return err
		}
		counts := make(map[string]int)
		for _, s := range scores {
			counts[s.Category]++
		}
		cats := make([]string, 0, len(counts))
		for c := range counts {
			cats = append(cats, c)
		}
		sort.Strings(cats)

		data := map[string]any{
			"user":          user,
			"total_ranked":  len(scores),
			"by_category":   counts,
			"category_list": cats,
		}
		return g.emit("profile.show", data, func() error {
			parts := make([]string, 0, len(cats))
			for _, c := range cats {
				parts = append(parts, fmt.Sprintf("%s=%d", c, counts[c]))
			}
			homeCity := ""
			if user.HomeCity != nil {
				homeCity = *user.HomeCity
			}
			_, _ = fmt.Fprintf(g.Out, "User:       @%s (%s)\n", user.Username, user.FullName)
			if homeCity != "" {
				_, _ = fmt.Fprintf(g.Out, "Home city:  %s\n", homeCity)
			}
			_, _ = fmt.Fprintf(g.Out, "Ranked:     %d (%s)\n", len(scores), strings.Join(parts, ", "))
			return nil
		})
	}

	cmd := &cobra.Command{
		Use:   "profile",
		Short: "Inspect your Beli profile, stats, members, and referral info",
		RunE:  showFn,
	}

	cmd.AddCommand(
		&cobra.Command{Use: "show", Short: "Show signed-in profile and category counts", RunE: showFn},
		newProfileStatsCmd(g),
		newProfileMemberCmd(g),
		newProfileReferralsCmd(g),
	)
	return cmd
}

func newProfileStatsCmd(g *GlobalOptions) *cobra.Command {
	var userID string
	var year int
	cmd := &cobra.Command{
		Use:   "stats",
		Short: "Show app rank, streak, ranked-this-year count, score averages, and follower counts",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, userID)
			if err != nil {
				return err
			}
			stats := fetchProfileStats(ctx, client, uid, year)
			return g.emit("profile.stats", stats, func() error {
				_, _ = fmt.Fprintf(g.Out, "App rank:        #%d\nRanked in year:  %d\nFollowers:       %d\nFollowing:       %d\nInvites left:    %d\nUnread notifs:   %d\n",
					stats.AppRank, stats.RankedThisYear, stats.FollowersCount, stats.FollowingCount, stats.InvitesRemaining, stats.UnreadNotifCount)
				if stats.ReferralLink != "" {
					_, _ = fmt.Fprintf(g.Out, "Referral link:   %s\n", stats.ReferralLink)
				}
				return nil
			})
		},
	}
	cmd.Flags().StringVar(&userID, "user", "", "target user UUID (defaults to signed-in user)")
	cmd.Flags().IntVar(&year, "year", 0, "optional year for ranked count")
	return cmd
}

func fetchProfileStats(ctx context.Context, client *beli.Client, uid string, year int) beli.ProfileStats {
	stats := beli.ProfileStats{UserID: uid}
	runFanout(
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

func newProfileMemberCmd(g *GlobalOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "member <username-or-uuid>",
		Short: "Look up any Beli member by username or UUID",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, _, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			res, err := client.GetMember(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return g.emit("profile.member", res, nil)
		},
	}
}

func newProfileReferralsCmd(g *GlobalOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "referrals",
		Short: "Show your Beli referral link and remaining invites",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
			if err != nil {
				return err
			}
			link, err := client.GetReferralLink(ctx)
			if err != nil {
				return err
			}
			rem, err := client.GetInvitesRemaining(ctx, uid)
			if err != nil {
				return err
			}
			return g.emit("profile.referrals", map[string]any{
				"referral_link":     link,
				"invites_remaining": rem,
			}, func() error {
				_, _ = fmt.Fprintf(g.Out, "Referral link:     %s\nInvites remaining: %d\n", link, rem)
				return nil
			})
		},
	}
}

func newSettingsCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "settings",
		Short: "Read or update Beli user settings",
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List your Beli user settings",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runUserQuery(cmd, "settings.list", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetUserSettings(ctx, uid)
			})
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "set <field_name> <value>",
		Short: "Update a Beli user setting (requires --confirm)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
			if err != nil {
				return err
			}
			return g.guardWrite(safety.TierMutation, "settings.set", "set_user_setting", args[0],
				map[string]any{"user": uid, "field_name": args[0], "value": args[1]},
				func() (any, error) { return client.SetUserSetting(ctx, uid, args[0], args[1]) },
				func(_ any) error {
					_, _ = fmt.Fprintf(g.Out, "Updated setting %s\n", args[0])
					return nil
				},
			)
		},
	})

	return cmd
}
