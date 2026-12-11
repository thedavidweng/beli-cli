package cli

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/export"
)

func newRankingsCmd(g *GlobalOptions) *cobra.Command {
	var categories []string
	var hasNotes, hasPhotos bool
	var limit int

	cmd := &cobra.Command{
		Use:   "rankings",
		Short: "List your ranked places with notes, photo counts, and Google Place IDs",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, err := g.authenticatedClient()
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
			for i := range ds.Places {
				p := &ds.Places[i]
				if hasNotes && strings.TrimSpace(p.Notes) == "" {
					continue
				}
				if hasPhotos && len(p.Photos) == 0 {
					continue
				}
				filtered = append(filtered, *p)
				if limit > 0 && len(filtered) >= limit {
					break
				}
			}

			if g.JSON {
				return writeJSON(g.Out, filtered)
			}
			tw := tabwriter.NewWriter(g.Out, 0, 2, 2, ' ', 0)
			_, _ = fmt.Fprintln(tw, "SCORE\tCAT\tNAME\tCITY\tPHOTOS\tNOTES\tPLACE_ID")
			for i := range filtered {
				p := &filtered[i]
				hasN := "no"
				if p.Notes != "" {
					hasN = "yes"
				}
				_, _ = fmt.Fprintf(tw, "%.1f\t%s\t%s\t%s\t%d\t%s\t%s\n",
					p.Score, p.Category, p.Name, p.City, len(p.Photos), hasN, p.PlaceID)
			}
			return tw.Flush()
		},
	}

	flags := cmd.Flags()
	flags.StringSliceVar(&categories, "category", nil, "filter by 3-letter Beli category codes (e.g. RES,COF)")
	flags.BoolVar(&hasNotes, "has-notes", false, "only show places with review notes")
	flags.BoolVar(&hasPhotos, "has-photos", false, "only show places with photos")
	flags.IntVar(&limit, "limit", 0, "limit number of places returned (0 = all)")
	return cmd
}
