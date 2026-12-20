package cli

import (
	"context"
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
		ds, err := collectRankingsDataset(ctx, client, categories, hasNotes, hasPhotos)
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
			header := "BIZ_ID\tSCORE\tCAT\tNAME\tCITY"
			if hasPhotos {
				header += "\tPHOTOS"
			}
			if hasNotes {
				header += "\tNOTES"
			}
			header += "\tPLACE_ID"
			return printTable(g.Out, header, func(tw *tabwriter.Writer) {
				for i := range filtered {
					p := &filtered[i]
					_, _ = fmt.Fprintf(tw, "%d\t%.1f\t%s\t%s\t%s", p.BusinessID, p.Score, p.Category, p.Name, p.City)
					if hasPhotos {
						_, _ = fmt.Fprintf(tw, "\t%d", len(p.Photos))
					}
					if hasNotes {
						hasN := "no"
						if p.Notes != "" {
							hasN = "yes"
						}
						_, _ = fmt.Fprintf(tw, "\t%s", hasN)
					}
					_, _ = fmt.Fprintf(tw, "\t%s\n", p.PlaceID)
				}
			})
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
	addCmd := &cobra.Command{
		Use:   "add <business_id>",
		Short: "Rank a venue on Beli (requires --confirm)",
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
			req := &beli.AddRankingRequest{
				Category:                      strings.ToUpper(addCat),
				UserID:                        uid,
				BusinessID:                    bizID,
				VersionSupportsMultiCategory:  true,
				HasAccessMultiCategory:        true,
				SupportsFeaturedListChallenge: true,
			}
			if cmd.Flags().Changed("value") {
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
				humanPrinter(g.Out, "Ranked business %d in %s\n", bizID, req.Category),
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
			bizID, err := parseIntArg("business_id", args[0])
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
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
				humanPrinter(g.Out, "Deleted ranking for business %d\n", bizID),
			)
		},
	}

	cmd.AddCommand(listCmd, addCmd, delCmd)
	return cmd
}

// collectRankingsDataset fetches only the datasets the listing actually
// displays: notes and photos endpoints are hit only when the corresponding
// --has-notes / --has-photos filters are requested.
func collectRankingsDataset(ctx context.Context, src export.BeliSource, categories []string, wantNotes, wantPhotos bool) (*export.Dataset, error) {
	need := export.NeedRankings | export.NeedLabels
	if wantNotes {
		need |= export.NeedNotes
	}
	if wantPhotos {
		need |= export.NeedPhotos
	}
	return export.Run(ctx, src, &export.Options{
		Categories:  categories,
		DryRun:      true,
		DataNeed:    need,
		Concurrency: 8,
	})
}
