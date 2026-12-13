package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/beli"
	"github.com/thedavidweng/beli-cli/internal/safety"
)

func fetchBookmarksByCategories(ctx context.Context, client *beli.Client, uid string, cats []string) ([]beli.Bookmark, error) {
	perCat := make([][]beli.Bookmark, len(cats))
	errs := make([]error, len(cats))
	var wg sync.WaitGroup
	wg.Add(len(cats))
	for i, cat := range cats {
		go func() {
			defer wg.Done()
			perCat[i], errs[i] = client.GetBookmarks(ctx, uid, cat)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	total := 0
	for _, items := range perCat {
		total += len(items)
	}
	all := make([]beli.Bookmark, 0, total)
	for _, items := range perCat {
		all = append(all, items...)
	}
	return all, nil
}

func newBookmarksCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "bookmarks",
		Short: "Manage your Beli Want-to-Try bookmarks",
	}

	var listCat string
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List your Want-to-Try bookmarks",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
			if err != nil {
				return err
			}
			cats := []string{"RES", "BAR", "COF", "DES", "BAK"}
			if strings.TrimSpace(listCat) != "" {
				cats = []string{strings.ToUpper(strings.TrimSpace(listCat))}
			}
			all, err := fetchBookmarksByCategories(ctx, client, uid, cats)
			if err != nil {
				return err
			}
			return g.emit("bookmarks.list", all, func() error {
				if len(all) == 0 {
					_, _ = fmt.Fprintln(g.Out, "No bookmarks found.")
					return nil
				}
				return printTable(g.Out, "BIZ_ID\tCAT\tNAME\tCITY\tPLACE_ID", func(tw *tabwriter.Writer) {
					for i := range all {
						b := &all[i]
						_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\n", b.Business.ID, b.Category, b.Business.Name, b.Business.City, b.Business.PlaceID)
					}
				})
			})
		},
	}
	listCmd.Flags().StringVar(&listCat, "category", "", "filter by 3-letter Beli category code")

	statusCmd := &cobra.Command{
		Use:   "status <business_id>",
		Short: "Check whether a business is bookmarked",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			bizID, err := parseIntArg("business_id", args[0])
			if err != nil {
				return err
			}
			return g.runUserQuery(cmd, "bookmarks.status", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetBookmarkStatus(ctx, uid, bizID)
			})
		},
	}

	var addCat string
	addCmd := &cobra.Command{
		Use:   "add <business_id>",
		Short: "Bookmark a business to Want-to-Try (requires --confirm)",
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
			cat := strings.ToUpper(addCat)
			return g.guardWrite(safety.TierMutation, "bookmarks.add", "add_bookmark", strconv.Itoa(bizID),
				map[string]any{"user_id": uid, "business_id": bizID, "category": cat},
				func() (any, error) {
					if err := client.AddBookmark(ctx, uid, bizID, cat); err != nil {
						return nil, err
					}
					return map[string]any{"bookmarked": true, "business_id": bizID, "category": cat}, nil
				},
				func(_ any) error {
					_, _ = fmt.Fprintf(g.Out, "Bookmarked business %d (%s)\n", bizID, cat)
					return nil
				},
			)
		},
	}
	addCmd.Flags().StringVar(&addCat, "category", "RES", "3-letter Beli category code")

	var rmCat string
	removeCmd := &cobra.Command{
		Use:   "remove <business_id>",
		Short: "Remove a Want-to-Try bookmark (requires --confirm)",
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
			cat := strings.ToUpper(rmCat)
			return g.guardWrite(safety.TierDestructive, "bookmarks.remove", "remove_bookmark", strconv.Itoa(bizID),
				map[string]any{"user_id": uid, "business_id": bizID, "category": cat},
				func() (any, error) {
					if err := client.RemoveBookmark(ctx, uid, bizID, cat); err != nil {
						return nil, err
					}
					return map[string]any{"removed": true, "business_id": bizID, "category": cat}, nil
				},
				func(_ any) error {
					_, _ = fmt.Fprintf(g.Out, "Removed bookmark for business %d\n", bizID)
					return nil
				},
			)
		},
	}
	removeCmd.Flags().StringVar(&rmCat, "category", "RES", "3-letter Beli category code")

	mutualCmd := &cobra.Command{
		Use:   "mutual <other_user_uuid>",
		Short: "List places bookmarked by both you and another user",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runUserQuery(cmd, "bookmarks.mutual", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetMutualBookmarks(ctx, uid, args[0])
			})
		},
	}

	cmd.AddCommand(listCmd, statusCmd, addCmd, removeCmd, mutualCmd)
	return cmd
}
