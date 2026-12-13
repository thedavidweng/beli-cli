package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/beli"

	"github.com/thedavidweng/beli-cli/internal/safety"
)

func newSocialCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "social",
		Short: "Explore followers, following, leaderboards, taste affinity, and follow/unfollow users",
	}

	var followersUser string
	followersCmd := &cobra.Command{
		Use:   "followers",
		Short: "List followers",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runUserQuery(cmd, "social.followers", followersUser, func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetFollowers(ctx, uid)
			})
		},
	}
	followersCmd.Flags().StringVar(&followersUser, "user", "", "target user UUID")

	var followingUser string
	followingCmd := &cobra.Command{
		Use:   "following",
		Short: "List accounts you follow",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runUserQuery(cmd, "social.following", followingUser, func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetFollowing(ctx, uid)
			})
		},
	}
	followingCmd.Flags().StringVar(&followingUser, "user", "", "target user UUID")

	reqCmd := &cobra.Command{
		Use:   "requests",
		Short: "List pending follow requests",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runUserQuery(cmd, "social.requests", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetFollowRequests(ctx, uid)
			})
		},
	}

	searchCmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search Beli users by name or handle",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runUserQuery(cmd, "social.search", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.SearchUsers(ctx, uid, args[0])
			})
		},
	}

	lbCmd := &cobra.Command{
		Use:   "leaderboard",
		Short: "Show your Beli ranking leaderboard",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runUserQuery(cmd, "social.leaderboard", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetLeaderboard(ctx, uid)
			})
		},
	}

	affinityCmd := &cobra.Command{
		Use:   "affinity <other_user_uuid>",
		Short: "Show taste correlation between you and another user",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runUserQuery(cmd, "social.affinity", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetAffinity(ctx, uid, args[0])
			})
		},
	}

	sharedCmd := &cobra.Command{
		Use:   "shared-meals <other_user_uuid>",
		Short: "List meals shared between you and another user",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runUserQuery(cmd, "social.shared-meals", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetSharedMeals(ctx, uid, args[0])
			})
		},
	}

	followCmd := &cobra.Command{
		Use:   "follow <user_uuid>",
		Short: "Follow a Beli user (requires --confirm)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
			if err != nil {
				return err
			}
			return g.guardWrite(safety.TierMutation, "social.follow", "follow_user", args[0],
				map[string]string{"follower": uid, "followed": args[0]},
				func() (any, error) { return client.FollowUser(ctx, uid, args[0]) },
				func(_ any) error {
					_, _ = fmt.Fprintf(g.Out, "Followed user %s\n", args[0])
					return nil
				},
			)
		},
	}

	unfollowCmd := &cobra.Command{
		Use:   "unfollow <follow_edge_id>",
		Short: "Unfollow a user by follow edge ID (requires --confirm)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			edgeID, err := parseIntArg("follow_edge_id", args[0])
			if err != nil {
				return err
			}
			client, _, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			now := time.Now().UTC().Format(time.RFC3339)
			return g.guardWrite(safety.TierDestructive, "social.unfollow", "unfollow_user", args[0],
				map[string]any{"follow_edge_id": edgeID, "unfollow_dt": now},
				func() (any, error) { return client.UnfollowUser(cmd.Context(), edgeID, now) },
				func(_ any) error {
					_, _ = fmt.Fprintf(g.Out, "Unfollowed edge %d\n", edgeID)
					return nil
				},
			)
		},
	}

	cmd.AddCommand(followersCmd, followingCmd, reqCmd, searchCmd, lbCmd, affinityCmd, sharedCmd, followCmd, unfollowCmd)
	return cmd
}

func newFeedCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "feed",
		Short: "Read your Beli activity feed, profile feed, and friend-ranked venues",
	}

	var tab string
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "Show your Beli newsfeed (--tab yours|profile)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
			if err != nil {
				return err
			}
			var res any
			if tab == "profile" {
				res, err = client.GetProfileFeed(ctx, uid)
			} else {
				res, err = client.GetYourFeed(ctx, uid)
			}
			if err != nil {
				return err
			}
			return g.emit("feed.list", res, nil)
		},
	}
	listCmd.Flags().StringVar(&tab, "tab", "yours", "feed tab: yours or profile")

	var aggCat string
	followingCmd := &cobra.Command{
		Use:   "following",
		Short: "Show aggregated places ranked by accounts you follow",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runUserQuery(cmd, "feed.following", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetFollowingAggFeed(ctx, uid, aggCat)
			})
		},
	}
	followingCmd.Flags().StringVar(&aggCat, "category", "RES", "3-letter Beli category code")

	itemCmd := &cobra.Command{
		Use:   "item <business_id>",
		Short: "Show photos, notes, likes, comments count, and tags for one venue",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			bizID, err := parseIntArg("business_id", args[0])
			if err != nil {
				return err
			}
			return g.runUserQuery(cmd, "feed.item", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetFeedItemData(ctx, uid, bizID)
			})
		},
	}

	cmd.AddCommand(listCmd, followingCmd, itemCmd)
	return cmd
}

func newNotificationsCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "notifications",
		Short: "Read or mark in-app Beli notifications as read",
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List in-app notifications",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runUserQuery(cmd, "notifications.list", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetNotifications(ctx, uid)
			})
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "unread",
		Short: "Show unread notification count",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
			if err != nil {
				return err
			}
			cnt, err := client.GetUnreadNotificationCount(ctx, uid)
			if err != nil {
				return err
			}
			return g.emit("notifications.unread", map[string]int{"unread": cnt}, func() error {
				_, _ = fmt.Fprintf(g.Out, "Unread notifications: %d\n", cnt)
				return nil
			})
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "mark-read",
		Short: "Mark all notifications as read (requires --confirm)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
			if err != nil {
				return err
			}
			return g.guardWrite(safety.TierMutation, "notifications.mark-read", "mark_notifications_read", uid, nil,
				func() (any, error) {
					if err := client.MarkNotificationsRead(ctx, uid); err != nil {
						return nil, err
					}
					return map[string]bool{"marked_read": true}, nil
				},
				func(_ any) error {
					_, _ = fmt.Fprintln(g.Out, "Marked notifications as read.")
					return nil
				},
			)
		},
	})

	return cmd
}

func newReservationsCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "reservations",
		Short: "Inspect Beli booked reservations, priority credits, postings, and availability",
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "booked",
		Short: "List your past and upcoming booked reservations",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runUserQuery(cmd, "reservations.booked", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetBookedReservations(ctx, uid)
			})
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "priority",
		Short: "Show your reservation priority level and credits",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runUserQuery(cmd, "reservations.priority", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetReservationPriority(ctx, uid)
			})
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "postings",
		Short: "Browse shared reservation postings on Beli",
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, _, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			res, err := client.GetReservationPostings(cmd.Context())
			if err != nil {
				return err
			}
			return g.emit("reservations.postings", res, nil)
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "available",
		Short: "Check available reservations for your account",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runUserQuery(cmd, "reservations.available", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetAvailableReservations(ctx, uid)
			})
		},
	})

	return cmd
}
