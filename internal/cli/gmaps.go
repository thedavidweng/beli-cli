package cli

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/export"
	"github.com/thedavidweng/beli-cli/internal/gmaps"
	"github.com/thedavidweng/beli-cli/internal/safety"
)

func newGMapsCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gmaps",
		Short: "Assist submitting exported Beli reviews and photos to Google Maps",
	}
	cmd.AddCommand(
		newGMapsOpenCmd(g),
		newGMapsAssistCmd(g),
		newGMapsUploadPhotosCmd(g),
	)
	return cmd
}

func newGMapsOpenCmd(g *GlobalOptions) *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "open",
		Short: "Sync progress and open the local Google Maps HTML dashboard",
		RunE: func(_ *cobra.Command, _ []string) error {
			if ds, err := export.LoadDataset(dir); err == nil {
				if err := export.RenderHelperHTML(dir, ds); err != nil {
					return err
				}
			}
			target := filepath.Join(dir, "gmaps-helper.html")
			if _, err := os.Stat(target); err != nil {
				return fmt.Errorf("helper not found at %s (run `beli export` first): %w", target, err)
			}
			if err := openTarget(target); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(g.Out, "Opened %s\n", target)
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", "./beli-export", "export directory containing export.json / gmaps-helper.html")
	return cmd
}

func newGMapsAssistCmd(g *GlobalOptions) *cobra.Command {
	var dir, category, mode string
	var hasNotes, hasPhotos, includeDone bool

	cmd := &cobra.Command{
		Use:   "assist",
		Short: "Step through exported places, copy reviews, reveal photos, and open Google Maps",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ds, err := export.LoadDataset(dir)
			if err != nil {
				return err
			}
			prog, err := export.LoadProgress(dir)
			if err != nil {
				return err
			}
			doneSet := make(map[int]bool, len(prog.CompletedBusinessIDs))
			for _, id := range prog.CompletedBusinessIDs {
				doneSet[id] = true
			}

			queue := make([]export.PlaceExport, 0, len(ds.Places))
			for i := range ds.Places {
				p := &ds.Places[i]
				if !includeDone && doneSet[p.BusinessID] {
					continue
				}
				if category != "" && !strings.EqualFold(p.Category, category) {
					continue
				}
				if hasNotes && strings.TrimSpace(p.Notes) == "" {
					continue
				}
				if hasPhotos && len(p.Photos) == 0 {
					continue
				}
				queue = append(queue, *p)
			}

			if len(queue) == 0 {
				_, _ = fmt.Fprintln(g.Out, "No matching pending places left.")
				return nil
			}

			absDir, err := filepath.Abs(dir)
			if err != nil {
				absDir = dir
			}

			reader := bufio.NewReader(cmd.InOrStdin())
			for idx := range queue {
				p := &queue[idx]
				stars := strings.Repeat("★", p.SuggestedStars) + strings.Repeat("☆", 5-p.SuggestedStars)
				primaryURL := p.GoogleMapsURL
				if mode == "review" && p.GoogleMapsWriteReviewURL != "" {
					primaryURL = p.GoogleMapsWriteReviewURL
				}
				absPhotoDir := ""
				if p.PhotoDir != "" {
					absPhotoDir = filepath.Join(absDir, filepath.FromSlash(p.PhotoDir))
				}

				_, _ = fmt.Fprintf(g.Out, "\n[%d/%d] %s (%s) | %.1f/10 -> %s\n",
					idx+1, len(queue), p.Name, p.Category, p.Score, stars)
				_, _ = fmt.Fprintf(g.Out, "Location: %s, %s | Photos: %d\n", p.City, p.Country, len(p.Photos))
				_, _ = fmt.Fprintf(g.Out, "Maps URL:   %s\n", p.GoogleMapsURL)
				if p.GoogleMapsWriteReviewURL != "" {
					_, _ = fmt.Fprintf(g.Out, "Quick rate: %s\n", p.GoogleMapsWriteReviewURL)
				}
				if absPhotoDir != "" {
					_, _ = fmt.Fprintf(g.Out, "Photo dir:  %s\n", absPhotoDir)
				}
				if p.SuggestedReviewText != "" {
					_, _ = fmt.Fprintf(g.Out, "Draft:\n  %s\n", strings.ReplaceAll(p.SuggestedReviewText, "\n", "\n  "))
				}

				for {
					_, _ = fmt.Fprint(g.Out, "Action [o=maps+photos+copy, r=quick-rate, c=copy, f=folder, d=done, s=skip, q=quit]: ")
					line, readErr := reader.ReadString('\n')
					if readErr != nil && line == "" {
						return nil
					}
					choice := strings.ToLower(strings.TrimSpace(line))
					switch choice {
					case "o", "":
						if p.SuggestedReviewText != "" {
							if err := copyToClipboard(p.SuggestedReviewText); err == nil {
								_, _ = fmt.Fprintln(g.Out, "  Copied review draft to clipboard.")
							}
						}
						if absPhotoDir != "" {
							_ = openTarget(absPhotoDir)
						}
						if err := openTarget(primaryURL); err != nil {
							_, _ = fmt.Fprintf(g.ErrOut, "  Failed to open URL: %v\n", err)
						}
					case "r":
						target := p.GoogleMapsWriteReviewURL
						if target == "" {
							target = p.GoogleMapsURL
						}
						if err := openTarget(target); err != nil {
							_, _ = fmt.Fprintf(g.ErrOut, "  Failed to open URL: %v\n", err)
						}
					case "c":
						if err := copyToClipboard(p.SuggestedReviewText); err != nil {
							_, _ = fmt.Fprintf(g.ErrOut, "  Clipboard error: %v\n", err)
						} else {
							_, _ = fmt.Fprintln(g.Out, "  Copied review draft to clipboard.")
						}
					case "f":
						if absPhotoDir == "" {
							_, _ = fmt.Fprintln(g.ErrOut, "  No photos for this place.")
						} else if err := openTarget(absPhotoDir); err != nil {
							_, _ = fmt.Fprintf(g.ErrOut, "  Failed to open folder: %v\n", err)
						}
					case "d":
						doneSet[p.BusinessID] = true
						if err := export.SaveProgress(dir, doneSet); err != nil {
							return err
						}
						_ = export.RenderHelperHTML(dir, ds)
						_, _ = fmt.Fprintln(g.Out, "  Marked done.")
						goto nextPlace
					case "s":
						goto nextPlace
					case "q":
						return nil
					default:
						_, _ = fmt.Fprintln(g.Out, "  Unknown choice; enter o, r, c, f, d, s, or q.")
					}
				}
			nextPlace:
			}
			_, _ = fmt.Fprintln(g.Out, "\nFinished current queue.")
			return nil
		},
	}

	flags := cmd.Flags()
	flags.StringVarP(&dir, "dir", "d", "./beli-export", "export directory containing export.json")
	flags.StringVar(&category, "category", "", "filter by 3-letter Beli category (e.g. RES)")
	flags.BoolVar(&hasNotes, "has-notes", false, "only places with Beli review notes")
	flags.BoolVar(&hasPhotos, "has-photos", false, "only places with downloaded photos")
	flags.StringVar(&mode, "mode", "place", "default link to open on 'o': place (Add Photos / Review page) or review (quick star-rating modal)")
	flags.BoolVar(&includeDone, "all", false, "include places already marked done")
	return cmd
}

func newGMapsUploadPhotosCmd(g *GlobalOptions) *cobra.Command {
	var dir, browser, category string
	var photosOnly bool
	var limit, placeID int

	cmd := &cobra.Command{
		Use:   "upload-photos",
		Short: "[experimental] Batch-upload exported photos to Google Maps via CUA browser automation",
		Long: "Experimental: uses cua-driver macOS Accessibility automation to open each pending place's\n" +
			"Google Maps page in your signed-in browser, click '+ Add photos & videos', upload its local\n" +
			"photos (without posting a rating or review), verify confirmation, and save gmaps-progress.json.\n\n" +
			"By default (--photos-only=true), places with written Beli review notes are skipped so you can\n" +
			"post written reviews separately. Requires macOS, cua-driver on PATH, and a signed-in browser.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := safety.Check(safety.TierMutation, g.ReadOnly, g.DryRun, g.Confirm); err != nil {
				return err
			}

			ds, err := export.LoadDataset(dir)
			if err != nil {
				return err
			}
			prog, err := export.LoadProgress(dir)
			if err != nil {
				return err
			}
			doneSet := make(map[int]bool, len(prog.CompletedBusinessIDs))
			for _, id := range prog.CompletedBusinessIDs {
				doneSet[id] = true
			}

			queue := gmaps.FilterQueue(ds, doneSet, gmaps.QueueOptions{
				PhotosOnly: photosOnly,
				Category:   category,
				BusinessID: placeID,
				Limit:      limit,
			})

			totalPhotos := 0
			for i := range queue {
				totalPhotos += len(queue[i].Photos)
			}

			if g.DryRun {
				mutations := make([]safety.PlannedMutation, 0, len(queue))
				for i := range queue {
					p := &queue[i]
					mutations = append(mutations, safety.PlannedMutation{
						Action: "gmaps_upload_photos",
						Target: fmt.Sprintf("%d:%s", p.BusinessID, p.Name),
						Payload: map[string]any{
							"photos":    len(p.Photos),
							"photo_dir": p.PhotoDir,
							"url":       p.GoogleMapsURL,
						},
					})
				}
				plan := safety.Plan{
					DryRun:           true,
					PlannedMutations: mutations,
				}
				return g.emit("gmaps.upload-photos", map[string]any{
					"experimental": true,
					"dry_run":      true,
					"queued":       len(queue),
					"total_photos": totalPhotos,
					"photos_only":  photosOnly,
					"plan":         plan,
				}, func() error {
					_, _ = fmt.Fprintf(g.Out, "[experimental][dry-run] %d place(s), %d photo(s) queued (photos-only=%v)\n",
						len(queue), totalPhotos, photosOnly)
					for i := range queue {
						p := &queue[i]
						_, _ = fmt.Fprintf(g.Out, "  %2d. %-40s (%d photo(s))  id=%d\n", i+1, p.Name, len(p.Photos), p.BusinessID)
					}
					return nil
				})
			}

			if len(queue) == 0 {
				return g.emit("gmaps.upload-photos", gmaps.UploadSummary{}, func() error {
					_, _ = fmt.Fprintln(g.Out, "No pending places with photos to upload.")
					return nil
				})
			}

			drv, err := gmaps.NewCUADriver()
			if err != nil {
				return err
			}
			session := fmt.Sprintf("beli-gmaps-%d", time.Now().Unix())
			target, err := gmaps.DetectBrowser(cmd.Context(), drv, session, browser)
			if err != nil {
				return err
			}

			uploader := &gmaps.Uploader{
				Driver:    drv,
				Session:   session,
				Target:    *target,
				ExportDir: dir,
			}
			defer uploader.EndSession(cmd.Context())

			if !g.JSON {
				_, _ = fmt.Fprintf(g.Out, "[experimental] Uploading %d place(s) (%d photo(s)) via %s...\n",
					len(queue), totalPhotos, target.AppName)
			}

			summary := gmaps.UploadSummary{
				Browser: *target,
				Queued:  len(queue),
				Results: make([]gmaps.PlaceResult, 0, len(queue)),
			}
			for i := range queue {
				p := &queue[i]
				res := uploader.UploadPlace(cmd.Context(), p)
				summary.Results = append(summary.Results, res)
				switch res.Status {
				case gmaps.StatusUploaded:
					summary.Uploaded++
					summary.Photos += res.Photos
					doneSet[p.BusinessID] = true
					if saveErr := export.SaveProgress(dir, doneSet); saveErr != nil {
						return saveErr
					}
				case gmaps.StatusSkipped:
					summary.Skipped++
				case gmaps.StatusFailed:
					summary.Failed++
				}
				if !g.JSON {
					_, _ = fmt.Fprintf(g.Out, "[%d/%d] %-8s %s (%d photo(s), %.1fs) %s\n",
						i+1, len(queue), strings.ToUpper(string(res.Status)), res.Name, res.Photos, float64(res.DurationMs)/1000, res.Detail)
				}
			}

			_ = export.RenderHelperHTML(dir, ds)

			entry := &safety.AuditEntry{
				Timestamp: time.Now().UTC().Format(time.RFC3339),
				Command:   "gmaps.upload-photos",
				Action:    "gmaps_upload_photos",
				Target:    dir,
				Status:    "ok",
			}
			if summary.Failed > 0 {
				entry.Status = "partial"
			}
			_ = safety.AppendAudit(g.auditPath(), entry)

			return g.emit("gmaps.upload-photos", map[string]any{
				"experimental": true,
				"summary":      summary,
			}, func() error {
				_, _ = fmt.Fprintf(g.Out, "\nDone: %d uploaded (%d photo(s)), %d skipped, %d failed. Progress synced to gmaps-progress.json and gmaps-helper.html.\n",
					summary.Uploaded, summary.Photos, summary.Skipped, summary.Failed)
				return nil
			})
		},
	}

	flags := cmd.Flags()
	flags.StringVarP(&dir, "dir", "d", "./beli-export", "export directory containing export.json and photos/")
	flags.BoolVar(&photosOnly, "photos-only", true, "skip places that have written Beli review notes")
	flags.StringVar(&browser, "browser", "", "macOS browser app name (default: auto-detect running browser)")
	flags.StringVar(&category, "category", "", "filter by 3-letter Beli category (e.g. RES)")
	flags.IntVar(&placeID, "place", 0, "upload only a single business_id")
	flags.IntVar(&limit, "limit", 0, "maximum number of places to process in one run (0 = all)")
	return cmd
}

func openTarget(target string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", target)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	default:
		cmd = exec.Command("xdg-open", target)
	}
	return cmd.Start()
}

func copyToClipboard(text string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "windows":
		cmd = exec.Command("clip")
	default:
		if _, err := exec.LookPath("wl-copy"); err == nil {
			cmd = exec.Command("wl-copy")
		} else {
			cmd = exec.Command("xclip", "-selection", "clipboard")
		}
	}
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}
