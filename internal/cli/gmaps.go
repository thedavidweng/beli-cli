package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/export"
)

type gmapsProgress struct {
	CompletedBusinessIDs []int `json:"completed_business_ids"`
}

func newGMapsCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gmaps",
		Short: "Assist submitting exported Beli reviews and photos to Google Maps",
	}
	cmd.AddCommand(
		newGMapsOpenCmd(g),
		newGMapsAssistCmd(g),
	)
	return cmd
}

func newGMapsOpenCmd(g *GlobalOptions) *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "open",
		Short: "Open the local Google Maps HTML review dashboard in your browser",
		RunE: func(_ *cobra.Command, _ []string) error {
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
	cmd.Flags().StringVarP(&dir, "dir", "d", "./beli-export", "export directory containing gmaps-helper.html")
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
			progressPath := filepath.Join(dir, "gmaps-progress.json")
			prog, err := loadProgress(progressPath)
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
							_, _ = fmt.Fprintln(g.Out, "  No photos for this place.")
						} else if err := openTarget(absPhotoDir); err != nil {
							_, _ = fmt.Fprintf(g.ErrOut, "  Failed to open folder: %v\n", err)
						}
					case "d":
						doneSet[p.BusinessID] = true
						if err := saveProgress(progressPath, doneSet); err != nil {
							return err
						}
						_, _ = fmt.Fprintln(g.Out, "  Marked done.")
						goto nextPlace
					case "s":
						goto nextPlace
					case "q":
						return nil
					default:
						_, _ = fmt.Fprintln(g.Out, "  Unknown choice; enter o, c, f, d, s, or q.")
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

func loadProgress(path string) (*gmapsProgress, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &gmapsProgress{}, nil
		}
		return nil, err
	}
	var prog gmapsProgress
	if err := json.Unmarshal(data, &prog); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &prog, nil
}

func saveProgress(path string, done map[int]bool) error {
	ids := make([]int, 0, len(done))
	for id, ok := range done {
		if ok {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	raw, err := json.MarshalIndent(gmapsProgress{CompletedBusinessIDs: ids}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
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
