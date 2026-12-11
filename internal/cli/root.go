package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/auth"
	"github.com/thedavidweng/beli-cli/internal/beli"
	clierr "github.com/thedavidweng/beli-cli/internal/errors"
	"github.com/thedavidweng/beli-cli/internal/output"
	"github.com/thedavidweng/beli-cli/internal/safety"
	"github.com/thedavidweng/beli-cli/internal/version"
)

type GlobalOptions struct {
	JSON        bool
	Pretty      bool
	ReadOnly    bool
	DryRun      bool
	Confirm     bool
	SessionFile string
	AuditFile   string
	Out         io.Writer
	ErrOut      io.Writer

	started   time.Time
	requestID string
	lastCmd   string
}

func NewRootCmd(ver string, out, errOut io.Writer) *cobra.Command {
	opts := &GlobalOptions{
		Out:       out,
		ErrOut:    errOut,
		started:   time.Now(),
		requestID: output.NewRequestID(),
	}
	cmd := &cobra.Command{
		Use:           "beli",
		Short:         "Local, agent-friendly CLI for Beli (search, rank, manage lists, export, and migrate to Google Maps)",
		Version:       ver,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(c *cobra.Command, _ []string) {
			opts.started = time.Now()
			opts.lastCmd = commandID(c)
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if opts.JSON {
				return opts.emit("root", version.Current(), nil)
			}
			return cmd.Help()
		},
	}
	cmd.SetOut(out)
	cmd.SetErr(errOut)

	flags := cmd.PersistentFlags()
	flags.BoolVar(&opts.JSON, "json", false, "output structured JSON envelope")
	flags.BoolVar(&opts.Pretty, "pretty", false, "indent JSON output")
	flags.BoolVar(&opts.ReadOnly, "read-only", false, "block all remote write operations (or BELI_READONLY=1)")
	flags.BoolVar(&opts.DryRun, "dry-run", false, "preview remote writes without executing them")
	flags.BoolVar(&opts.Confirm, "confirm", false, "confirm remote write or destructive operations")
	flags.StringVar(&opts.SessionFile, "session-file", "", "path to session token file")
	flags.StringVar(&opts.AuditFile, "audit-file", "", "path to JSONL mutation audit log")

	cmd.AddCommand(
		newAuthCmd(opts),
		newProfileCmd(opts),
		newSettingsCmd(opts),
		newSearchCmd(opts),
		newDiscoverCmd(opts),
		newPlaceCmd(opts),
		newRankingsCmd(opts),
		newBookmarksCmd(opts),
		newNotesCmd(opts),
		newVisitsCmd(opts),
		newPhotosCmd(opts),
		newGuidesCmd(opts),
		newListsCmd(opts),
		newSocialCmd(opts),
		newFeedCmd(opts),
		newNotificationsCmd(opts),
		newReservationsCmd(opts),
		newExportCmd(opts),
		newGMapsCmd(opts),
		newAPICmd(opts),
		newAuditCmd(opts),
		newDoctorCmd(opts),
		newCompletionCmd(opts),
		newVersionCmd(opts),
	)
	return cmd
}

func Execute(ver string) int {
	cmd := NewRootCmd(ver, os.Stdout, os.Stderr)
	return ExecuteCmd(cmd)
}

func ExecuteCmd(cmd *cobra.Command) int {
	if err := cmd.Execute(); err != nil {
		coded := classifyError(err)
		jsonFlag, _ := cmd.Flags().GetBool("json")
		prettyFlag, _ := cmd.Flags().GetBool("pretty")
		if jsonFlag {
			_ = output.WriteError(cmd.OutOrStdout(), prettyFlag, commandID(cmd), output.NewRequestID(), coded, time.Now())
		} else {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), coded.Error())
		}
		return coded.ExitCode()
	}
	return 0
}

func commandID(cmd *cobra.Command) string {
	path := strings.TrimPrefix(cmd.CommandPath(), "beli")
	path = strings.TrimSpace(path)
	if path == "" {
		return "root"
	}
	return strings.ReplaceAll(path, " ", ".")
}

func classifyError(err error) *clierr.Error {
	var existing *clierr.Error
	if errors.As(err, &existing) {
		return existing
	}
	var apiErr *beli.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusUnauthorized:
			return clierr.New(clierr.AuthSessionExpired, "Beli session unauthorized or expired; run `beli auth login`", clierr.CatAuth, false, err)
		case http.StatusTooManyRequests:
			return clierr.New(clierr.RateLimited, "Beli API rate limit reached; retry shortly", clierr.CatNetwork, true, err)
		default:
			return clierr.New(clierr.APIError, apiErr.Error(), clierr.CatAPI, apiErr.StatusCode >= 500, err)
		}
	}
	return clierr.FromError(err)
}

func (g *GlobalOptions) emit(cmdName string, data any, humanFn func() error) error {
	if g.JSON {
		if cmdName == "" {
			cmdName = g.lastCmd
		}
		return output.WriteSuccess(g.Out, g.Pretty, cmdName, g.requestID, data, g.started)
	}
	if humanFn != nil {
		return humanFn()
	}
	enc := json.NewEncoder(g.Out)
	enc.SetIndent("", "  ")
	return enc.Encode(data)
}

func (g *GlobalOptions) guardWrite(
	tier safety.OperationTier,
	cmdName, action, target string,
	payload any,
	execFn func() (any, error),
	humanFn func(result any) error,
) error {
	if err := safety.Check(tier, g.ReadOnly, g.DryRun, g.Confirm); err != nil {
		return err
	}
	if g.DryRun {
		plan := safety.Plan{
			DryRun: true,
			PlannedMutations: []safety.PlannedMutation{
				{Action: action, Target: target, Payload: payload},
			},
		}
		return g.emit(cmdName, plan, func() error {
			_, _ = fmt.Fprintf(g.Out, "[dry-run] Planned %s on %s\n", action, target)
			return nil
		})
	}

	res, err := execFn()
	auditPath := g.auditPath()
	entry := &safety.AuditEntry{
		RequestID: g.requestID,
		Command:   cmdName,
		Action:    action,
		Target:    target,
		Status:    "ok",
	}
	if err != nil {
		entry.Status = "error"
		entry.Error = err.Error()
		_ = safety.AppendAudit(auditPath, entry)
		return err
	}
	_ = safety.AppendAudit(auditPath, entry)
	return g.emit(cmdName, res, func() error {
		if humanFn != nil {
			return humanFn(res)
		}
		_, _ = fmt.Fprintf(g.Out, "Completed %s on %s\n", action, target)
		return nil
	})
}

func (g *GlobalOptions) auditPath() string {
	if g.AuditFile != "" {
		return g.AuditFile
	}
	p, err := safety.DefaultAuditPath()
	if err != nil {
		return ""
	}
	return p
}

func (g *GlobalOptions) sessionStore() (*auth.Store, error) {
	path := g.SessionFile
	if path == "" {
		var err error
		path, err = auth.DefaultSessionPath()
		if err != nil {
			return nil, err
		}
	}
	return auth.NewStore(path), nil
}

func (g *GlobalOptions) authenticatedClient() (*beli.Client, *auth.Session, error) {
	store, err := g.sessionStore()
	if err != nil {
		return nil, nil, err
	}
	sess, err := store.Load()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, clierr.New(clierr.AuthRequired, "not logged in; run `beli auth login` first", clierr.CatAuth, false, err)
		}
		return nil, nil, err
	}
	if sess.AccessToken == "" && sess.RefreshToken == "" {
		return nil, nil, clierr.New(clierr.AuthRequired, "stored session has no tokens; run `beli auth login`", clierr.CatAuth, false, nil)
	}
	client := beli.NewClient(&beli.ClientOptions{
		MinInterval:  beli.DefaultMinInterval,
		AccessToken:  sess.AccessToken,
		RefreshToken: sess.RefreshToken,
		OnTokenUpdate: func(access, refresh string) {
			sess.AccessToken = access
			if refresh != "" {
				sess.RefreshToken = refresh
			}
			_ = store.Save(sess)
		},
	})
	return client, sess, nil
}

func (g *GlobalOptions) resolveUserID(ctx context.Context, client *beli.Client, sess *auth.Session, override string) (string, error) {
	if s := strings.TrimSpace(override); s != "" {
		return s, nil
	}
	if sess != nil && strings.TrimSpace(sess.UserID) != "" {
		return sess.UserID, nil
	}
	u, err := client.GetLoggedIn(ctx)
	if err != nil {
		return "", err
	}
	return u.ID, nil
}

func formatExpiry(token string) string {
	if token == "" {
		return "none"
	}
	exp, err := auth.JWTExpiry(token)
	if err != nil {
		return "unknown"
	}
	rem := time.Until(exp).Round(time.Second)
	if rem <= 0 {
		return fmt.Sprintf("expired (%s)", exp.Format(time.RFC3339))
	}
	return fmt.Sprintf("valid for %s (until %s)", rem, exp.Format(time.RFC3339))
}
