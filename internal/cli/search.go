package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/app"
	"github.com/thedavidweng/beli-cli/internal/beli"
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
				return printTable(g.Out, "BIZ_ID\tCAT\tNAME\tADDRESS\tPLACE_ID", func(tw *tabwriter.Writer) {
					for _, item := range preds {
						p, ok := item.(map[string]any)
						if !ok {
							continue
						}
						sf, _ := p["structured_formatting"].(map[string]any)
						_, _ = fmt.Fprintf(tw, "%v\t%v\t%v\t%v\t%v\n",
							p["business"], p["default_category"], sf["main_text"], sf["secondary_text"], p["place_id"])
					}
				})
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
			client, uid, err := g.withUser(ctx, "")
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
				view := newTableView("ID\tNAME\tCITY\tCUISINES\tPLACE_ID", len(items))
				for i := range items {
					b := &items[i]
					view.addRow(strconv.Itoa(b.ID), b.Name, b.City, strings.Join(b.Cuisines, ","), b.PlaceID)
				}
				return view.writeTo(g.Out)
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
			return g.runUserQuery(cmd, "discover.popular", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetPopularInCity(ctx, uid, args[0], popCat)
			})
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
			bizID, err := parseIntArg("business_id", args[0])
			if err != nil {
				return err
			}
			return g.runUserQuery(cmd, "discover.similar", "", func(ctx context.Context, client *beli.Client, uid string) (any, error) {
				return client.GetPlacesLikeThis(ctx, uid, bizID, simCat, simLimit)
			})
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
			if q := newLowerNeedle(cityQuery); q.active() {
				filtered := make([]string, 0)
				for _, c := range cities {
					if q.matches(c) {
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

func fetchPlaceInfo(ctx context.Context, client *beli.Client, uid string, bizID int, category string) map[string]any {
	return app.FetchPlaceInfo(ctx, client, uid, bizID, category)
}

func fetchPlaceScores(ctx context.Context, client *beli.Client, uid string, bizID int) map[string]any {
	return app.FetchPlaceScores(ctx, client, uid, bizID)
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
			bizID, err := parseIntArg("business_id", args[0])
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
			if err != nil {
				return err
			}
			data := fetchPlaceInfo(ctx, client, uid, bizID, infoCat)
			return g.emit("place.info", data, nil)
		},
	}
	infoCmd.Flags().StringVar(&infoCat, "category", "RES", "3-letter Beli category code")

	dishesCmd := &cobra.Command{
		Use:   "dishes <business_id>",
		Short: "List recommended dishes for a business",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			bizID, err := parseIntArg("business_id", args[0])
			if err != nil {
				return err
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
			bizID, err := parseIntArg("business_id", args[0])
			if err != nil {
				return err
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
			bizID, err := parseIntArg("business_id", args[0])
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
			if err != nil {
				return err
			}
			return g.emit("place.scores", fetchPlaceScores(ctx, client, uid, bizID), nil)
		},
	}

	linkCmd := &cobra.Command{
		Use:   "link <business_id>",
		Short: "Fetch shareable Beli link for a business",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			bizID, err := parseIntArg("business_id", args[0])
			if err != nil {
				return err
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
