package cli

import (
	"fmt"
	"strconv"
	"time"

	"github.com/spf13/cobra"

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
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, followersUser)
			if err != nil {
				return err
			}
			res, err := client.GetFollowers(ctx, uid)
			if err != nil {
				return err
			}
			return g.emit("social.followers", res, nil)
		},
	}
	followersCmd.Flags().StringVar(&followersUser, "user", "", "target user UUID")

	var followingUser string
	followingCmd := &cobra.Command{
		Use:   "following",
		Short: "List accounts you follow",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, followingUser)
			if err != nil {
				return err
			}
			res, err := client.GetFollowing(ctx, uid)
			if err != nil {
				return err
			}
			return g.emit("social.following", res, nil)
		},
	}
	followingCmd.Flags().StringVar(&followingUser, "user", "", "target user UUID")

	reqCmd := &cobra.Command{
		Use:   "requests",
		Short: "List pending follow requests",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
			if err != nil {
				return err
			}
			res, err := client.GetFollowRequests(ctx, uid)
			if err != nil {
				return err
			}
			return g.emit("social.requests", res, nil)
		},
	}

	searchCmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search Beli users by name or handle",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
			if err != nil {
				return err
			}
			res, err := client.SearchUsers(ctx, uid, args[0])
			if err != nil {
				return err
			}
			return g.emit("social.search", res, nil)
		},
	}

	lbCmd := &cobra.Command{
		Use:   "leaderboard",
		Short: "Show your Beli ranking leaderboard",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
			if err != nil {
				return err
			}
			res, err := client.GetLeaderboard(ctx, uid)
			if err != nil {
				return err
			}
			return g.emit("social.leaderboard", res, nil)
		},
	}

	affinityCmd := &cobra.Command{
		Use:   "affinity <other_user_uuid>",
		Short: "Show taste correlation between you and another user",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
			if err != nil {
				return err
			}
			res, err := client.GetAffinity(ctx, uid, args[0])
			if err != nil {
				return err
			}
			return g.emit("social.affinity", res, nil)
		},
	}

	sharedCmd := &cobra.Command{
		Use:   "shared-meals <other_user_uuid>",
		Short: "List meals shared between you and another user",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
			if err != nil {
				return err
			}
			res, err := client.GetSharedMeals(ctx, uid, args[0])
			if err != nil {
				return err
			}
			return g.emit("social.shared-meals", res, nil)
		},
	}

	followCmd := &cobra.Command{
		Use:   "follow <user_uuid>",
		Short: "Follow a Beli user (requires --confirm)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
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
			edgeID, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("invalid follow_edge_id %q: %w", args[0], err)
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
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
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
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
			if err != nil {
				return err
			}
			res, err := client.GetFollowingAggFeed(ctx, uid, aggCat)
			if err != nil {
				return err
			}
			return g.emit("feed.following", res, nil)
		},
	}
	followingCmd.Flags().StringVar(&aggCat, "category", "RES", "3-letter Beli category code")

	itemCmd := &cobra.Command{
		Use:   "item <business_id>",
		Short: "Show photos, notes, likes, comments count, and tags for one venue",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			bizID, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("invalid business_id %q: %w", args[0], err)
			}
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
			if err != nil {
				return err
			}
			res, err := client.GetFeedItemData(ctx, uid, bizID)
			if err != nil {
				return err
			}
			return g.emit("feed.item", res, nil)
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
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
			if err != nil {
				return err
			}
			res, err := client.GetNotifications(ctx, uid)
			if err != nil {
				return err
			}
			return g.emit("notifications.list", res, nil)
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "unread",
		Short: "Show unread notification count",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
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
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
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
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
			if err != nil {
				return err
			}
			res, err := client.GetBookedReservations(ctx, uid)
			if err != nil {
				return err
			}
			return g.emit("reservations.booked", res, nil)
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "priority",
		Short: "Show your reservation priority level and credits",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
			if err != nil {
				return err
			}
			res, err := client.GetReservationPriority(ctx, uid)
			if err != nil {
				return err
			}
			return g.emit("reservations.priority", res, nil)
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
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
			if err != nil {
				return err
			}
			res, err := client.GetAvailableReservations(ctx, uid)
			if err != nil {
				return err
			}
			return g.emit("reservations.available", res, nil)
		},
	})

	return cmd
}
