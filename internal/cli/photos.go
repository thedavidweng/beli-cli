package cli

import (
	"fmt"
	"strconv"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/beli"
	"github.com/thedavidweng/beli-cli/internal/safety"
)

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
			client, uid, err := g.withUser(ctx, "")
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
				return printTable(g.Out, "PHOTO_ID\tBIZ_ID\tFAV\tDESCRIPTION\tURL", func(tw *tabwriter.Writer) {
					for i := range filtered {
						p := &filtered[i]
						_, _ = fmt.Fprintf(tw, "%d\t%d\t%v\t%s\t%s\n", p.ID, p.Business, bool(p.FavoriteDish), p.Description, p.BestImageURL())
					}
				})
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
			bizID, err := parseIntArg("business_id", args[0])
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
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
			pid, err := parseIntArg("photo_id", args[0])
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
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
			pid, err := parseIntArg("photo_id", args[0])
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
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
