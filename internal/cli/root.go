package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/auth"
	"github.com/thedavidweng/beli-cli/internal/beli"
)

type GlobalOptions struct {
	JSON        bool
	SessionFile string
	Out         io.Writer
	ErrOut      io.Writer
}

func NewRootCmd(version string, out, errOut io.Writer) *cobra.Command {
	opts := &GlobalOptions{Out: out, ErrOut: errOut}
	cmd := &cobra.Command{
		Use:           "beli",
		Short:         "Export your Beli rankings, notes, and photos for backup or Google Maps",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if opts.JSON {
				return writeJSON(out, map[string]string{
					"name":    cmd.Name(),
					"version": version,
				})
			}
			return cmd.Help()
		},
	}
	cmd.SetOut(out)
	cmd.SetErr(errOut)

	flags := cmd.PersistentFlags()
	flags.BoolVar(&opts.JSON, "json", false, "output structured JSON")
	flags.StringVar(&opts.SessionFile, "session-file", "", "path to session token file (default: user config dir)")

	cmd.AddCommand(
		newAuthCmd(opts),
		newProfileCmd(opts),
		newRankingsCmd(opts),
		newExportCmd(opts),
		newGMapsCmd(opts),
	)
	return cmd
}

func Execute(version string) int {
	cmd := NewRootCmd(version, os.Stdout, os.Stderr)
	if err := cmd.Execute(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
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

func (g *GlobalOptions) authenticatedClient() (*beli.Client, error) {
	store, err := g.sessionStore()
	if err != nil {
		return nil, err
	}
	sess, err := store.Load()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("not logged in; run `beli auth login` first")
		}
		return nil, err
	}
	if sess.AccessToken == "" && sess.RefreshToken == "" {
		return nil, errors.New("stored session has no tokens; run `beli auth login`")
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
	return client, nil
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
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
