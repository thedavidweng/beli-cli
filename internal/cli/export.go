package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/export"
)

func newExportCmd(g *GlobalOptions) *cobra.Command {
	var outDir string
	var categories []string
	var downloadPhotos, includeBookmarks, onlyWithContent, dryRun, openHelper bool
	var concurrency int
	var thresholdSpec string

	cmd := &cobra.Command{
		Use:   "export",
		Short: "Export rankings, notes, photos, CSV, and Google Maps review helper",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			thresholds, err := export.ParseStarThresholds(thresholdSpec)
			if err != nil {
				return err
			}
			client, err := g.authenticatedClient()
			if err != nil {
				return err
			}

			ds, err := export.Run(ctx, client, &export.Options{
				OutputDir:        outDir,
				Categories:       categories,
				DownloadPhotos:   downloadPhotos,
				IncludeBookmarks: includeBookmarks,
				OnlyWithContent:  onlyWithContent,
				Concurrency:      concurrency,
				DryRun:           dryRun,
				StarThresholds:   thresholds,
			})
			if err != nil {
				return err
			}

			if openHelper && !dryRun {
				_ = openTarget(filepath.Join(outDir, "gmaps-helper.html"))
			}

			if g.JSON {
				return writeJSON(g.Out, map[string]any{
					"output_dir": outDir,
					"dry_run":    dryRun,
					"user":       ds.User,
					"summary":    ds.Summary,
				})
			}

			s := ds.Summary
			if dryRun {
				_, _ = fmt.Fprintf(g.Out, "[dry-run] Would export %d places (%d with notes, %d with photos, %d total photos) to %s\n",
					s.TotalPlaces, s.PlacesWithNotes, s.PlacesWithPhotos, s.TotalPhotos, outDir)
				return nil
			}
			_, _ = fmt.Fprintf(g.Out, "Exported %d places (%d with notes, %d with photos)\n",
				s.TotalPlaces, s.PlacesWithNotes, s.PlacesWithPhotos)
			if downloadPhotos {
				_, _ = fmt.Fprintf(g.Out, "Photos: %d downloaded, %d already present, %d failed (of %d total)\n",
					s.DownloadedPhotos, s.SkippedPhotos, s.FailedPhotos, s.TotalPhotos)
			}
			_, _ = fmt.Fprintf(g.Out, "Files:\n  %s\n  %s\n  %s\n",
				filepath.Join(outDir, "export.json"),
				filepath.Join(outDir, "reviews.csv"),
				filepath.Join(outDir, "gmaps-helper.html"))
			return nil
		},
	}

	flags := cmd.Flags()
	flags.StringVarP(&outDir, "out", "o", "./beli-export", "output directory for exported files and photos")
	flags.StringSliceVar(&categories, "category", nil, "limit export to specific category codes (default: all)")
	flags.BoolVar(&downloadPhotos, "photos", true, "download full-resolution user photos")
	flags.BoolVar(&includeBookmarks, "include-bookmarks", false, "also export Want-to-Try bookmarks")
	flags.BoolVar(&onlyWithContent, "only-with-content", false, "only export places that have notes or photos")
	flags.IntVar(&concurrency, "concurrency", 4, "concurrent photo download workers (1-8)")
	flags.StringVar(&thresholdSpec, "star-thresholds", "8.5,7.0,5.0,3.0", "Beli score cutoffs for 5,4,3,2 Google Maps stars")
	flags.BoolVar(&dryRun, "dry-run", false, "fetch metadata and print counts without writing files")
	flags.BoolVar(&openHelper, "open-helper", false, "open gmaps-helper.html in your default browser after export")
	return cmd
}
