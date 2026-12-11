package cli

import (
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func newSearchCmd(g *GlobalOptions) *cobra.Command {
	var city string
	cmd := &cobra.Command{
		Use:   "search <term>",
		Short: "Search Beli businesses, cuisines, neighborhoods, and lists",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, _, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			res, err := client.SearchApp(cmd.Context(), args[0], city)
			if err != nil {
				return err
			}
			return g.emit("search", res, func() error {
				m, ok := res.(map[string]any)
				if !ok {
					_, _ = fmt.Fprintln(g.Out, res)
					return nil
				}
				preds, _ := m["predictions"].([]any)
				if len(preds) == 0 {
					_, _ = fmt.Fprintln(g.Out, "No matching places found.")
					return nil
				}
				tw := tabwriter.NewWriter(g.Out, 0, 2, 2, ' ', 0)
				_, _ = fmt.Fprintln(tw, "BIZ_ID\tCAT\tNAME\tADDRESS\tPLACE_ID")
				for _, item := range preds {
					p, ok := item.(map[string]any)
					if !ok {
						continue
					}
					sf, _ := p["structured_formatting"].(map[string]any)
					_, _ = fmt.Fprintf(tw, "%v\t%v\t%v\t%v\t%v\n",
						p["business"], p["default_category"], sf["main_text"], sf["secondary_text"], p["place_id"])
				}
				return tw.Flush()
			})
		},
	}
	cmd.Flags().StringVar(&city, "city", "", "city bias (e.g. \"Vancouver, BC\", \"New York, NY\")")
	return cmd
}

func newDiscoverCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "discover",
		Short: "Discover trending, popular, and similar venues, cities, and cuisines",
	}

	var trendCat string
	var trendLimit int
	trendCmd := &cobra.Command{
		Use:   "trending",
		Short: "List trending businesses in a category",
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
			items, err := client.GetTrending(ctx, uid, trendCat)
			if err != nil {
				return err
			}
			if trendLimit > 0 && len(items) > trendLimit {
				items = items[:trendLimit]
			}
			return g.emit("discover.trending", items, func() error {
				tw := tabwriter.NewWriter(g.Out, 0, 2, 2, ' ', 0)
				_, _ = fmt.Fprintln(tw, "ID\tNAME\tCITY\tCUISINES\tPLACE_ID")
				for i := range items {
					b := &items[i]
					_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\n", b.ID, b.Name, b.City, strings.Join(b.Cuisines, ","), b.PlaceID)
				}
				return tw.Flush()
			})
		},
	}
	trendCmd.Flags().StringVar(&trendCat, "category", "RES", "3-letter Beli category code")
	trendCmd.Flags().IntVar(&trendLimit, "limit", 25, "max results to return (0 = all)")

	var popCat string
	popCmd := &cobra.Command{
		Use:   "popular <city>",
		Short: "List popular businesses in a city (e.g. \"Vancouver, BC\")",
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
			res, err := client.GetPopularInCity(ctx, uid, args[0], popCat)
			if err != nil {
				return err
			}
			return g.emit("discover.popular", res, nil)
		},
	}
	popCmd.Flags().StringVar(&popCat, "category", "RES", "3-letter Beli category code")

	var simCat string
	var simLimit int
	simCmd := &cobra.Command{
		Use:   "similar <business_id>",
		Short: "Find places similar to a given business ID",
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
			res, err := client.GetPlacesLikeThis(ctx, uid, bizID, simCat, simLimit)
			if err != nil {
				return err
			}
			return g.emit("discover.similar", res, nil)
		},
	}
	simCmd.Flags().StringVar(&simCat, "category", "RES", "3-letter Beli category code")
	simCmd.Flags().IntVar(&simLimit, "limit", 5, "number of similar places")

	var topOnly bool
	var cityQuery string
	citiesCmd := &cobra.Command{
		Use:   "cities",
		Short: "List Beli cities (--top for featured cities, --query to filter)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, _, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			var cities []string
			if topOnly {
				cities, err = client.GetTopCities(cmd.Context())
			} else {
				cities, err = client.GetAllCities(cmd.Context())
			}
			if err != nil {
				return err
			}
			if q := strings.ToLower(strings.TrimSpace(cityQuery)); q != "" {
				filtered := make([]string, 0)
				for _, c := range cities {
					if strings.Contains(strings.ToLower(c), q) {
						filtered = append(filtered, c)
					}
				}
				cities = filtered
			}
			return g.emit("discover.cities", cities, func() error {
				for _, c := range cities {
					_, _ = fmt.Fprintln(g.Out, c)
				}
				return nil
			})
		},
	}
	citiesCmd.Flags().BoolVar(&topOnly, "top", false, "only list featured top cities")
	citiesCmd.Flags().StringVar(&cityQuery, "query", "", "substring filter")

	cuisinesCmd := &cobra.Command{
		Use:   "cuisines",
		Short: "List all Beli cuisine tags",
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, _, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			cuisines, err := client.GetAllCuisines(cmd.Context())
			if err != nil {
				return err
			}
			return g.emit("discover.cuisines", cuisines, func() error {
				for _, c := range cuisines {
					_, _ = fmt.Fprintln(g.Out, c)
				}
				return nil
			})
		},
	}

	filtersCmd := &cobra.Command{
		Use:   "filters",
		Short: "Show available discovery filter facets",
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, _, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			res, err := client.GetFilterConfigs(cmd.Context())
			if err != nil {
				return err
			}
			return g.emit("discover.filters", res, nil)
		},
	}

	cmd.AddCommand(trendCmd, popCmd, simCmd, citiesCmd, cuisinesCmd, filtersCmd)
	return cmd
}

func newPlaceCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "place",
		Short: "Inspect a venue's ratings, histogram, dishes, photos, friend notes, and share link",
	}

	var infoCat string
	infoCmd := &cobra.Command{
		Use:   "info <business_id>",
		Short: "Aggregate full details for a business (count rated, rec score, friend notes, dishes, bookmark status)",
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
			countRated, _ := client.GetBusinessCountRated(ctx, bizID)
			recScore, _ := client.GetRecScore(ctx, uid, bizID, infoCat)
			friendNotes, _ := client.GetBusinessFriendText(ctx, uid, bizID)
			friendsBmk, _ := client.GetFriendsBookmarked(ctx, uid, bizID)
			dishes, _ := client.GetBusinessDishes(ctx, bizID)
			bmkStatus, _ := client.GetBookmarkStatus(ctx, uid, bizID)
			visits, _ := client.GetVisitDates(ctx, uid, bizID)
			tagged, _ := client.GetTaggedUsers(ctx, uid, bizID)

			data := map[string]any{
				"business_id":        bizID,
				"count_rated":        countRated,
				"rec_score":          recScore,
				"bookmark_status":    bmkStatus,
				"visit_dates":        visits,
				"tagged_users":       tagged,
				"friend_notes":       friendNotes,
				"friends_bookmarked": friendsBmk,
				"recommended_dishes": dishes,
			}
			return g.emit("place.info", data, nil)
		},
	}
	infoCmd.Flags().StringVar(&infoCat, "category", "RES", "3-letter Beli category code")

	dishesCmd := &cobra.Command{
		Use:   "dishes <business_id>",
		Short: "List recommended dishes for a business",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			bizID, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("invalid business_id %q: %w", args[0], err)
			}
			client, _, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			res, err := client.GetBusinessDishes(cmd.Context(), bizID)
			if err != nil {
				return err
			}
			return g.emit("place.dishes", res, nil)
		},
	}

	var page, pageSize int
	var photoQuery string
	var followingOnly bool
	photosCmd := &cobra.Command{
		Use:   "photos <business_id>",
		Short: "Browse community or following photos for a business",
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
			if followingOnly {
				uid, err := g.resolveUserID(ctx, client, sess, "")
				if err != nil {
					return err
				}
				res, err := client.GetFollowingPhotos(ctx, uid, bizID)
				if err != nil {
					return err
				}
				return g.emit("place.photos", res, nil)
			}
			res, err := client.GetMemberPhotos(ctx, bizID, page, pageSize, photoQuery)
			if err != nil {
				return err
			}
			return g.emit("place.photos", res, nil)
		},
	}
	photosCmd.Flags().IntVar(&page, "page", 1, "page number")
	photosCmd.Flags().IntVar(&pageSize, "page-size", 20, "photos per page")
	photosCmd.Flags().StringVar(&photoQuery, "query", "", "search dish/caption text")
	photosCmd.Flags().BoolVar(&followingOnly, "following", false, "only photos from accounts you follow")

	scoresCmd := &cobra.Command{
		Use:   "scores <business_id>",
		Short: "Show rating count, histogram, and recommendation score for a business",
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
			cnt, _ := client.GetBusinessCountRated(ctx, bizID)
			hist, _ := client.GetBusinessHistogram(ctx, bizID)
			rec, _ := client.GetRecScore(ctx, uid, bizID, "RES")
			return g.emit("place.scores", map[string]any{
				"business_id": bizID,
				"count_rated": cnt,
				"histogram":   hist,
				"rec_score":   rec,
			}, nil)
		},
	}

	linkCmd := &cobra.Command{
		Use:   "link <business_id>",
		Short: "Fetch shareable Beli link for a business",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			bizID, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("invalid business_id %q: %w", args[0], err)
			}
			client, _, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			res, err := client.GetBusinessLink(cmd.Context(), bizID)
			if err != nil {
				return err
			}
			return g.emit("place.link", res, nil)
		},
	}

	cmd.AddCommand(infoCmd, dishesCmd, photosCmd, scoresCmd, linkCmd)
	return cmd
}
