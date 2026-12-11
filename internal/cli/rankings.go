package cli

import (
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/beli"
	"github.com/thedavidweng/beli-cli/internal/export"
	"github.com/thedavidweng/beli-cli/internal/safety"
)

func newRankingsCmd(g *GlobalOptions) *cobra.Command {
	var categories []string
	var cityFilter string
	var minScore float64
	var hasNotes, hasPhotos bool
	var limit int

	listRun := func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		client, _, err := g.authenticatedClient()
		if err != nil {
			return err
		}
		ds, err := export.Run(ctx, client, &export.Options{
			Categories:     categories,
			DownloadPhotos: false,
			DryRun:         true,
		})
		if err != nil {
			return err
		}

		filtered := make([]export.PlaceExport, 0, len(ds.Places))
		cityNeedle := strings.ToLower(strings.TrimSpace(cityFilter))
		for i := range ds.Places {
			p := &ds.Places[i]
			if hasNotes && strings.TrimSpace(p.Notes) == "" {
				continue
			}
			if hasPhotos && len(p.Photos) == 0 {
				continue
			}
			if minScore > 0 && p.Score < minScore {
				continue
			}
			if cityNeedle != "" && !strings.Contains(strings.ToLower(p.City), cityNeedle) {
				continue
			}
			filtered = append(filtered, *p)
			if limit > 0 && len(filtered) >= limit {
				break
			}
		}

		return g.emit("rankings.list", filtered, func() error {
			tw := tabwriter.NewWriter(g.Out, 0, 2, 2, ' ', 0)
			_, _ = fmt.Fprintln(tw, "BIZ_ID\tSCORE\tCAT\tNAME\tCITY\tPHOTOS\tNOTES\tPLACE_ID")
			for i := range filtered {
				p := &filtered[i]
				hasN := "no"
				if p.Notes != "" {
					hasN = "yes"
				}
				_, _ = fmt.Fprintf(tw, "%d\t%.1f\t%s\t%s\t%s\t%d\t%s\t%s\n",
					p.BusinessID, p.Score, p.Category, p.Name, p.City, len(p.Photos), hasN, p.PlaceID)
			}
			return tw.Flush()
		})
	}

	cmd := &cobra.Command{
		Use:   "rankings",
		Short: "List, add, or delete your Beli venue rankings",
		RunE:  listRun,
	}
	bindListFlags := func(c *cobra.Command) {
		f := c.Flags()
		f.StringSliceVar(&categories, "category", nil, "filter by 3-letter Beli category codes (e.g. RES,COF)")
		f.StringVar(&cityFilter, "city", "", "filter by city substring")
		f.Float64Var(&minScore, "min-score", 0, "minimum Beli score (0-10)")
		f.BoolVar(&hasNotes, "has-notes", false, "only show places with review notes")
		f.BoolVar(&hasPhotos, "has-photos", false, "only show places with photos")
		f.IntVar(&limit, "limit", 0, "limit number of places returned (0 = all)")
	}
	bindListFlags(cmd)

	listCmd := &cobra.Command{Use: "list", Short: "List ranked venues", RunE: listRun}
	bindListFlags(listCmd)

	var addCat, visitDate, noteText string
	var sentiment float64
	var setSentiment bool
	addCmd := &cobra.Command{
		Use:   "add <business_id>",
		Short: "Rank a venue on Beli (requires --confirm)",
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
			req := &beli.AddRankingRequest{
				Category:                      strings.ToUpper(addCat),
				UserID:                        uid,
				BusinessID:                    bizID,
				VersionSupportsMultiCategory:  true,
				HasAccessMultiCategory:        true,
				SupportsFeaturedListChallenge: true,
			}
			if cmd.Flags().Changed("value") || setSentiment {
				req.Value = &sentiment
			}
			if visitDate != "" {
				req.VisitDates = []string{visitDate}
				req.VisitDateOnRank = visitDate
			}
			return g.guardWrite(safety.TierMutation, "rankings.add", "add_ranking", strconv.Itoa(bizID), req,
				func() (any, error) {
					res, err := client.AddRanking(ctx, req)
					if err != nil {
						return nil, err
					}
					if strings.TrimSpace(noteText) != "" {
						_, _ = client.SetUserNote(ctx, uid, bizID, noteText)
					}
					return res, nil
				},
				func(_ any) error {
					_, _ = fmt.Fprintf(g.Out, "Ranked business %d in %s\n", bizID, req.Category)
					return nil
				},
			)
		},
	}
	addCmd.Flags().StringVar(&addCat, "category", "RES", "3-letter Beli category code")
	addCmd.Flags().Float64Var(&sentiment, "value", 0, "optional initial sentiment seed value")
	addCmd.Flags().StringVar(&visitDate, "visit-date", "", "optional visit date (YYYY-MM-DD)")
	addCmd.Flags().StringVar(&noteText, "note", "", "optional review note to attach after ranking")

	delCmd := &cobra.Command{
		Use:   "delete <business_id>",
		Short: "Soft-delete a venue ranking from your list (requires --confirm)",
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
			return g.guardWrite(safety.TierDestructive, "rankings.delete", "delete_ranking", strconv.Itoa(bizID),
				map[string]any{"user_id": uid, "business_id": bizID},
				func() (any, error) {
					if err := client.DeleteRanking(ctx, uid, bizID); err != nil {
						return nil, err
					}
					return map[string]any{"deleted": true, "business_id": bizID}, nil
				},
				func(_ any) error {
					_, _ = fmt.Fprintf(g.Out, "Deleted ranking for business %d\n", bizID)
					return nil
				},
			)
		},
	}

	cmd.AddCommand(listCmd, addCmd, delCmd)
	return cmd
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
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
			if err != nil {
				return err
			}
			cats := []string{"RES", "BAR", "COF", "DES", "BAK"}
			if strings.TrimSpace(listCat) != "" {
				cats = []string{strings.ToUpper(strings.TrimSpace(listCat))}
			}
			var all []beli.Bookmark
			for _, c := range cats {
				bms, err := client.GetBookmarks(ctx, uid, c)
				if err != nil {
					return err
				}
				all = append(all, bms...)
			}
			return g.emit("bookmarks.list", all, func() error {
				if len(all) == 0 {
					_, _ = fmt.Fprintln(g.Out, "No bookmarks found.")
					return nil
				}
				tw := tabwriter.NewWriter(g.Out, 0, 2, 2, ' ', 0)
				_, _ = fmt.Fprintln(tw, "BIZ_ID\tCAT\tNAME\tCITY\tPLACE_ID")
				for i := range all {
					b := &all[i]
					_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\n", b.Business.ID, b.Category, b.Business.Name, b.Business.City, b.Business.PlaceID)
				}
				return tw.Flush()
			})
		},
	}
	listCmd.Flags().StringVar(&listCat, "category", "", "filter by 3-letter Beli category code")

	statusCmd := &cobra.Command{
		Use:   "status <business_id>",
		Short: "Check whether a business is bookmarked",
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
			res, err := client.GetBookmarkStatus(ctx, uid, bizID)
			if err != nil {
				return err
			}
			return g.emit("bookmarks.status", res, nil)
		},
	}

	var addCat string
	addCmd := &cobra.Command{
		Use:   "add <business_id>",
		Short: "Bookmark a business to Want-to-Try (requires --confirm)",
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
			ctx := cmd.Context()
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			uid, err := g.resolveUserID(ctx, client, sess, "")
			if err != nil {
				return err
			}
			res, err := client.GetMutualBookmarks(ctx, uid, args[0])
			if err != nil {
				return err
			}
			return g.emit("bookmarks.mutual", res, nil)
		},
	}

	cmd.AddCommand(listCmd, statusCmd, addCmd, removeCmd, mutualCmd)
	return cmd
}

func newNotesCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "notes",
		Short: "Read, write, or clear your Beli venue review notes",
	}

	var bizFilter int
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List your active review notes",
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
			notes, err := client.GetUserNotes(ctx, uid, "NOTES")
			if err != nil {
				return err
			}
			active := make([]beli.TextNote, 0, len(notes))
			for _, n := range notes {
				if n.EndDT != nil && strings.TrimSpace(*n.EndDT) != "" {
					continue
				}
				if bizFilter > 0 && n.Business != bizFilter {
					continue
				}
				active = append(active, n)
			}
			return g.emit("notes.list", active, func() error {
				tw := tabwriter.NewWriter(g.Out, 0, 2, 2, ' ', 0)
				_, _ = fmt.Fprintln(tw, "BIZ_ID\tDATE\tNOTE")
				for _, n := range active {
					_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\n", n.Business, n.StartDT, strings.ReplaceAll(strings.TrimSpace(n.Value), "\n", " "))
				}
				return tw.Flush()
			})
		},
	}
	listCmd.Flags().IntVar(&bizFilter, "business", 0, "filter by business ID")

	setCmd := &cobra.Command{
		Use:   "set <business_id> <text>",
		Short: "Set review note text for a business (requires --confirm)",
		Args:  cobra.ExactArgs(2),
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
			return g.guardWrite(safety.TierMutation, "notes.set", "set_note", strconv.Itoa(bizID),
				map[string]any{"user": uid, "business": bizID, "value": args[1]},
				func() (any, error) { return client.SetUserNote(ctx, uid, bizID, args[1]) },
				func(_ any) error {
					_, _ = fmt.Fprintf(g.Out, "Saved note for business %d\n", bizID)
					return nil
				},
			)
		},
	}

	delCmd := &cobra.Command{
		Use:   "delete <business_id>",
		Short: "Clear your review note for a business (requires --confirm)",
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
			return g.guardWrite(safety.TierDestructive, "notes.delete", "delete_note", strconv.Itoa(bizID),
				map[string]any{"user": uid, "business": bizID},
				func() (any, error) {
					if err := client.DeleteUserNote(ctx, uid, bizID); err != nil {
						return nil, err
					}
					return map[string]any{"deleted": true, "business_id": bizID}, nil
				},
				func(_ any) error {
					_, _ = fmt.Fprintf(g.Out, "Cleared note for business %d\n", bizID)
					return nil
				},
			)
		},
	}

	cmd.AddCommand(listCmd, setCmd, delCmd)
	return cmd
}

func newVisitsCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "visits",
		Short: "View or record venue visit dates",
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "list <business_id>",
		Short: "List your visit dates for a business",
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
			dates, err := client.GetVisitDates(ctx, uid, bizID)
			if err != nil {
				return err
			}
			return g.emit("visits.list", map[string]any{"business_id": bizID, "visit_dates": dates}, func() error {
				for _, d := range dates {
					_, _ = fmt.Fprintln(g.Out, d)
				}
				return nil
			})
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "add <business_id> <YYYY-MM-DD>",
		Short: "Record a visit date for a business (requires --confirm)",
		Args:  cobra.ExactArgs(2),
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
			return g.guardWrite(safety.TierMutation, "visits.add", "add_visit", strconv.Itoa(bizID),
				map[string]any{"user": uid, "business": bizID, "visit_date": args[1]},
				func() (any, error) { return client.AddVisitDate(ctx, uid, bizID, args[1]) },
				func(_ any) error {
					_, _ = fmt.Fprintf(g.Out, "Recorded visit %s for business %d\n", args[1], bizID)
					return nil
				},
			)
		},
	})

	return cmd
}

func newPhotosCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "photos",
		Short: "List, upload, like, or unlike Beli venue photos",
	}

	var bizFilter int
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List all photos you uploaded to Beli",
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
			photos, err := client.GetUserPhotos(ctx, uid)
			if err != nil {
				return err
			}
			filtered := make([]beli.Photo, 0, len(photos))
			for i := range photos {
				p := &photos[i]
				if bizFilter > 0 && p.Business != bizFilter {
					continue
				}
				filtered = append(filtered, *p)
			}
			return g.emit("photos.list", filtered, func() error {
				tw := tabwriter.NewWriter(g.Out, 0, 2, 2, ' ', 0)
				_, _ = fmt.Fprintln(tw, "PHOTO_ID\tBIZ_ID\tFAV\tDESCRIPTION\tURL")
				for i := range filtered {
					p := &filtered[i]
					_, _ = fmt.Fprintf(tw, "%d\t%d\t%v\t%s\t%s\n", p.ID, p.Business, bool(p.FavoriteDish), p.Description, p.BestImageURL())
				}
				return tw.Flush()
			})
		},
	}
	listCmd.Flags().IntVar(&bizFilter, "business", 0, "filter by business ID")

	var caption string
	var favDish bool
	uploadCmd := &cobra.Command{
		Use:   "upload <business_id> <file_path>",
		Short: "Upload a photo to a Beli venue (requires --confirm)",
		Args:  cobra.ExactArgs(2),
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
			return g.guardWrite(safety.TierMutation, "photos.upload", "upload_photo", strconv.Itoa(bizID),
				map[string]any{"business_id": bizID, "file": args[1], "description": caption, "favorite_dish": favDish},
				func() (any, error) {
					return client.UploadPhoto(ctx, uid, bizID, args[1], caption, favDish)
				},
				func(_ any) error {
					_, _ = fmt.Fprintf(g.Out, "Uploaded %s to business %d\n", args[1], bizID)
					return nil
				},
			)
		},
	}
	uploadCmd.Flags().StringVar(&caption, "caption", "", "photo caption / dish name")
	uploadCmd.Flags().BoolVar(&favDish, "favorite-dish", false, "mark photo as a favorite dish")

	likeCmd := &cobra.Command{
		Use:   "like <photo_id>",
		Short: "Like a photo (requires --confirm)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pid, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("invalid photo_id %q: %w", args[0], err)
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
			return g.guardWrite(safety.TierMutation, "photos.like", "like_photo", strconv.Itoa(pid),
				map[string]any{"photo_id": pid},
				func() (any, error) {
					if err := client.LikePhoto(ctx, uid, pid); err != nil {
						return nil, err
					}
					return map[string]any{"liked": true, "photo_id": pid}, nil
				}, nil,
			)
		},
	}

	unlikeCmd := &cobra.Command{
		Use:   "unlike <photo_id>",
		Short: "Unlike a photo (requires --confirm)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pid, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("invalid photo_id %q: %w", args[0], err)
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
			return g.guardWrite(safety.TierMutation, "photos.unlike", "unlike_photo", strconv.Itoa(pid),
				map[string]any{"photo_id": pid},
				func() (any, error) {
					if err := client.UnlikePhoto(ctx, uid, pid); err != nil {
						return nil, err
					}
					return map[string]any{"unliked": true, "photo_id": pid}, nil
				}, nil,
			)
		},
	}

	cmd.AddCommand(listCmd, uploadCmd, likeCmd, unlikeCmd)
	return cmd
}
