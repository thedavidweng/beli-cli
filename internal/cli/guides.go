package cli

import (
	"context"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/beli"

	"github.com/thedavidweng/beli-cli/internal/safety"
)

func newGuidesCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "guides",
		Short: "Read, create, and manage Beli user guides",
	}

	var listUser string
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List Beli guides for yourself or another user",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runUserQuery(cmd, "guides.list", listUser, func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetUserGuides(ctx, uid)
			})
		},
	}
	listCmd.Flags().StringVar(&listUser, "user", "", "target user UUID (defaults to signed-in user)")

	var itemsUser string
	itemsCmd := &cobra.Command{
		Use:   "items",
		Short: "List all venue items across your guides",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runUserQuery(cmd, "guides.items", itemsUser, func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetUserGuideItems(ctx, uid)
			})
		},
	}
	itemsCmd.Flags().StringVar(&itemsUser, "user", "", "target user UUID (defaults to signed-in user)")

	showCmd := &cobra.Command{
		Use:   "show <guide_id>",
		Short: "Show one guide in full detail",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			gid, err := parseIntArg("guide_id", args[0])
			if err != nil {
				return err
			}
			return g.runUserQuery(cmd, "guides.show", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetUserGuideDetail(ctx, uid, gid)
			})
		},
	}

	var desc, city, cat string
	createCmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a new Beli guide (requires --confirm)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
			if err != nil {
				return err
			}
			return g.guardWrite(safety.TierMutation, "guides.create", "create_guide", args[0],
				map[string]any{"name": args[0], "description": desc, "city": city, "category": cat},
				func() (any, error) { return client.CreateUserGuide(ctx, uid, args[0], desc, city, cat) },
				func(_ any) error {
					_, _ = fmt.Fprintf(g.Out, "Created guide %q\n", args[0])
					return nil
				},
			)
		},
	}
	createCmd.Flags().StringVar(&desc, "description", "", "guide description")
	createCmd.Flags().StringVar(&city, "city", "", "optional guide city")
	createCmd.Flags().StringVar(&cat, "category", "", "optional guide category code")

	var itemNote string
	addItemCmd := &cobra.Command{
		Use:   "add-item <guide_id> <business_id>",
		Short: "Add a venue to a Beli guide (requires --confirm)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			gid, err := parseIntArg("guide_id", args[0])
			if err != nil {
				return err
			}
			bizID, err := parseIntArg("business_id", args[1])
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
			if err != nil {
				return err
			}
			return g.guardWrite(safety.TierMutation, "guides.add-item", "add_guide_item", fmt.Sprintf("%d:%d", gid, bizID),
				map[string]any{"guide": gid, "business": bizID, "note": itemNote},
				func() (any, error) { return client.AddGuideItem(ctx, uid, gid, bizID, itemNote) },
				func(_ any) error {
					_, _ = fmt.Fprintf(g.Out, "Added business %d to guide %d\n", bizID, gid)
					return nil
				},
			)
		},
	}
	addItemCmd.Flags().StringVar(&itemNote, "note", "", "optional note for this guide item")

	rmItemCmd := &cobra.Command{
		Use:   "remove-item <business_id>",
		Short: "Remove a venue from your guide items (requires --confirm)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			bizID, err := parseIntArg("business_id", args[0])
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
			if err != nil {
				return err
			}
			return g.guardWrite(safety.TierDestructive, "guides.remove-item", "remove_guide_item", strconv.Itoa(bizID),
				map[string]any{"business": bizID},
				func() (any, error) {
					if err := client.RemoveGuideItem(ctx, uid, bizID); err != nil {
						return nil, err
					}
					return map[string]any{"removed": true, "business_id": bizID}, nil
				}, nil,
			)
		},
	}

	cmd.AddCommand(listCmd, itemsCmd, showCmd, createCmd, addItemCmd, rmItemCmd)
	return cmd
}

func newListsCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "lists",
		Short: "Browse Beli curated lists, shortlists, and featured challenges",
	}

	var pubUser string
	pubCmd := &cobra.Command{
		Use:   "published",
		Short: "List Beli curated lists (or lists for a specific --user UUID)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, _, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			res, err := client.GetPublishedLists(cmd.Context(), pubUser)
			if err != nil {
				return err
			}
			return g.emit("lists.published", res, nil)
		},
	}
	pubCmd.Flags().StringVar(&pubUser, "user", "", "optional user UUID to list user-scoped published lists")

	citiesCmd := &cobra.Command{
		Use:   "cities",
		Short: "List cities that have Beli curated lists",
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, _, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			cities, err := client.GetPublishedListCities(cmd.Context())
			if err != nil {
				return err
			}
			return g.emit("lists.cities", cities, func() error {
				for _, c := range cities {
					_, _ = fmt.Fprintln(g.Out, c)
				}
				return nil
			})
		},
	}

	shortCmd := &cobra.Command{
		Use:   "shortlist",
		Short: "Show your Beli shortlist",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runUserQuery(cmd, "lists.shortlist", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetShortList(ctx, uid)
			})
		},
	}

	chalCmd := &cobra.Command{
		Use:   "challenges",
		Short: "Show your featured list challenges and progress",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runUserQuery(cmd, "lists.challenges", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetChallenges(ctx, uid)
			})
		},
	}

	cmd.AddCommand(pubCmd, citiesCmd, shortCmd, chalCmd)
	return cmd
}
