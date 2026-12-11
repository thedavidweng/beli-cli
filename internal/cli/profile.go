package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

func newProfileCmd(g *GlobalOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "profile",
		Short: "Show your Beli profile and ranking summary",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			user, err := client.GetLoggedIn(ctx)
			if err != nil {
				return err
			}
			scores, err := client.GetUserScores(ctx, user.ID)
			if err != nil {
				return err
			}
			counts := make(map[string]int)
			for _, s := range scores {
				counts[s.Category]++
			}
			cats := make([]string, 0, len(counts))
			for c := range counts {
				cats = append(cats, c)
			}
			sort.Strings(cats)

			if g.JSON {
				return writeJSON(g.Out, map[string]any{
					"user":          user,
					"total_ranked":  len(scores),
					"by_category":   counts,
					"category_list": cats,
				})
			}

			parts := make([]string, 0, len(cats))
			for _, c := range cats {
				parts = append(parts, fmt.Sprintf("%s=%d", c, counts[c]))
			}
			homeCity := ""
			if user.HomeCity != nil {
				homeCity = *user.HomeCity
			}
			_, _ = fmt.Fprintf(g.Out, "User:       @%s (%s)\n", user.Username, user.FullName)
			if homeCity != "" {
				_, _ = fmt.Fprintf(g.Out, "Home city:  %s\n", homeCity)
			}
			_, _ = fmt.Fprintf(g.Out, "Ranked:     %d (%s)\n", len(scores), strings.Join(parts, ", "))
			return nil
		},
	}
}
