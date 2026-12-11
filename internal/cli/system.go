package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/doctor"
	clierr "github.com/thedavidweng/beli-cli/internal/errors"
	"github.com/thedavidweng/beli-cli/internal/safety"
	"github.com/thedavidweng/beli-cli/internal/version"
)

func newAPICmd(g *GlobalOptions) *cobra.Command {
	var host, bodyRaw string
	cmd := &cobra.Command{
		Use:   "api <METHOD> <path>",
		Short: "Send an authenticated request to any Beli API endpoint (writes require --confirm)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			method := strings.ToUpper(strings.TrimSpace(args[0]))
			endpoint := strings.TrimSpace(args[1])

			var parsedBody any
			if strings.TrimSpace(bodyRaw) != "" {
				if err := json.Unmarshal([]byte(bodyRaw), &parsedBody); err != nil {
					return clierr.New(clierr.InvalidArguments, "invalid --body JSON", clierr.CatValidation, false, err)
				}
			}

			client, _, err := g.authenticatedClient()
			if err != nil {
				return err
			}

			if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
				res, err := client.RawRequest(cmd.Context(), method, host, endpoint, parsedBody)
				if err != nil {
					return err
				}
				return g.emit("api", res, nil)
			}

			tier := safety.TierMutation
			if method == http.MethodDelete {
				tier = safety.TierDestructive
			}
			return g.guardWrite(tier, "api", "raw_"+strings.ToLower(method), endpoint, parsedBody,
				func() (any, error) { return client.RawRequest(cmd.Context(), method, host, endpoint, parsedBody) },
				nil,
			)
		},
	}
	cmd.Flags().StringVar(&host, "host", "api", "target backend host: api or onboard")
	cmd.Flags().StringVar(&bodyRaw, "body", "", "JSON request body")
	return cmd
}

func newAuditCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "audit",
		Short: "Inspect local JSONL mutation audit logs",
	}

	var limit int
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List recorded remote mutations",
		RunE: func(_ *cobra.Command, _ []string) error {
			entries, err := safety.ReadAudit(g.auditPath(), limit)
			if err != nil {
				return err
			}
			return g.emit("audit.list", entries, func() error {
				if len(entries) == 0 {
					_, _ = fmt.Fprintln(g.Out, "No audit entries recorded.")
					return nil
				}
				tw := tabwriter.NewWriter(g.Out, 0, 2, 2, ' ', 0)
				_, _ = fmt.Fprintln(tw, "TIMESTAMP\tCOMMAND\tACTION\tTARGET\tSTATUS")
				for _, e := range entries {
					_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", e.Timestamp, e.Command, e.Action, e.Target, e.Status)
				}
				return tw.Flush()
			})
		},
	}
	listCmd.Flags().IntVar(&limit, "limit", 50, "max recent entries to show (0 = all)")
	cmd.AddCommand(listCmd)
	return cmd
}

func newDoctorCmd(g *GlobalOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Verify session permissions, JWT expiry, Bitwarden CLI, and Beli API connectivity",
		RunE: func(cmd *cobra.Command, _ []string) error {
			store, err := g.sessionStore()
			if err != nil {
				return err
			}
			report := doctor.Run(cmd.Context(), store.Path)
			return g.emit("doctor", report, func() error {
				for _, c := range report.Checks {
					_, _ = fmt.Fprintf(g.Out, "[%-4s] %-20s %s\n", strings.ToUpper(c.Status), c.Name, c.Detail)
				}
				return nil
			})
		},
	}
}

func newCompletionCmd(g *GlobalOptions) *cobra.Command {
	return &cobra.Command{
		Use:       "completion [bash|zsh|fish|powershell]",
		Short:     "Generate shell completion script",
		Args:      cobra.ExactArgs(1),
		ValidArgs: []string{"bash", "zsh", "fish", "powershell"},
		RunE: func(cmd *cobra.Command, args []string) error {
			root := cmd.Root()
			switch args[0] {
			case "bash":
				return root.GenBashCompletion(g.Out)
			case "zsh":
				return root.GenZshCompletion(g.Out)
			case "fish":
				return root.GenFishCompletion(g.Out, true)
			case "powershell":
				return root.GenPowerShellCompletionWithDesc(g.Out)
			default:
				return clierr.New(clierr.InvalidArguments, "unsupported shell: "+args[0], clierr.CatValidation, false, nil)
			}
		},
	}
}

func newVersionCmd(g *GlobalOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print CLI version and build metadata",
		RunE: func(_ *cobra.Command, _ []string) error {
			info := version.Current()
			return g.emit("version", info, func() error {
				_, _ = fmt.Fprintf(g.Out, "beli %s (commit %s, built %s by %s)\n",
					info.Version, info.Commit, info.Date, info.BuiltBy)
				return nil
			})
		},
	}
}
