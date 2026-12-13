package cli

import (
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/beli"
	"github.com/thedavidweng/beli-cli/internal/safety"
)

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
			client, uid, err := g.withUser(ctx, "")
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
				return printTable(g.Out, "BIZ_ID\tDATE\tNOTE", func(tw *tabwriter.Writer) {
					for _, n := range active {
						_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\n", n.Business, n.StartDT, strings.ReplaceAll(strings.TrimSpace(n.Value), "\n", " "))
					}
				})
			})
		},
	}
	listCmd.Flags().IntVar(&bizFilter, "business", 0, "filter by business ID")

	setCmd := &cobra.Command{
		Use:   "set <business_id> <text>",
		Short: "Set review note text for a business (requires --confirm)",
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
			bizID, err := parseIntArg("business_id", args[0])
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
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
			bizID, err := parseIntArg("business_id", args[0])
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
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
			bizID, err := parseIntArg("business_id", args[0])
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			client, uid, err := g.withUser(ctx, "")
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
