package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/auth"
	"github.com/thedavidweng/beli-cli/internal/beli"
	clierr "github.com/thedavidweng/beli-cli/internal/errors"
)

func newAuthCmd(g *GlobalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Authenticate and manage your local Beli session",
	}
	cmd.AddCommand(
		newAuthLoginCmd(g),
		newAuthStatusCmd(g),
		newAuthRefreshCmd(g),
		newAuthLogoutCmd(g),
	)
	return cmd
}

func newAuthLoginCmd(g *GlobalOptions) *cobra.Command {
	var email, phone, password, refreshToken, bwItem, bwSession string

	cmd := &cobra.Command{
		Use:   "login",
		Short: "Log in to Beli via email/phone, refresh token, or Bitwarden CLI",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			store, err := g.sessionStore()
			if err != nil {
				return err
			}

			client := beli.NewClient(&beli.ClientOptions{MinInterval: beli.DefaultMinInterval})

			switch {
			case strings.TrimSpace(refreshToken) != "":
				client = beli.NewClient(&beli.ClientOptions{
					MinInterval:  beli.DefaultMinInterval,
					RefreshToken: strings.TrimSpace(refreshToken),
				})
				if _, err := client.RefreshAccessToken(ctx); err != nil {
					return fmt.Errorf("refresh token login failed: %w", err)
				}
			case strings.TrimSpace(bwItem) != "":
				creds, err := auth.LoadFromBitwarden(ctx, bwItem, bwSession)
				if err != nil {
					return err
				}
				if _, err := client.Login(ctx, creds.Username, creds.Password); err != nil {
					return fmt.Errorf("beli login failed: %w", err)
				}
			default:
				id := firstNonEmpty(email, phone, os.Getenv("BELI_EMAIL"), os.Getenv("BELI_PHONE"))
				pw := firstNonEmpty(password, os.Getenv("BELI_PASSWORD"))
				if id == "" || pw == "" {
					return clierr.New(clierr.InvalidArguments, "provide --bw-item, --refresh-token, or --email/--phone + --password (or BELI_EMAIL/BELI_PASSWORD)", clierr.CatValidation, false, nil)
				}
				if _, err := client.Login(ctx, id, pw); err != nil {
					return fmt.Errorf("beli login failed: %w", err)
				}
			}

			user, err := client.GetLoggedIn(ctx)
			if err != nil {
				return fmt.Errorf("verify logged-in user: %w", err)
			}
			tokens := client.Tokens()
			sess := &auth.Session{
				UserID:       user.ID,
				Username:     user.Username,
				AccessToken:  tokens.Access,
				RefreshToken: tokens.Refresh,
			}
			if err := store.Save(sess); err != nil {
				return err
			}

			return g.emit("auth.login", map[string]any{
				"authenticated": true,
				"user_id":       user.ID,
				"username":      user.Username,
				"session_file":  store.Path,
			}, func() error {
				_, _ = fmt.Fprintf(g.Out, "Logged in as @%s (%s)\nSession saved to %s\n", user.Username, user.ID, store.Path)
				return nil
			})
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&email, "email", "", "Beli account email (or BELI_EMAIL)")
	flags.StringVar(&phone, "phone", "", "Beli account phone number (or BELI_PHONE)")
	flags.StringVar(&password, "password", "", "Beli account password (or BELI_PASSWORD)")
	flags.StringVar(&refreshToken, "refresh-token", "", "resume from an existing 7-day Beli refresh JWT")
	flags.StringVar(&bwItem, "bw-item", "", "Bitwarden item name or ID to fetch credentials from via `bw`")
	flags.StringVar(&bwSession, "bw-session", "", "Bitwarden session key (defaults to BW_SESSION env var)")
	return cmd
}

func newAuthRefreshCmd(g *GlobalOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "refresh",
		Short: "Refresh your access token using the stored 7-day refresh token",
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, sess, err := g.authenticatedClient()
			if err != nil {
				return err
			}
			newAccess, err := client.RefreshAccessToken(cmd.Context())
			if err != nil {
				return err
			}
			return g.emit("auth.refresh", map[string]any{
				"refreshed":    true,
				"user_id":      sess.UserID,
				"username":     sess.Username,
				"access_token": formatExpiry(newAccess),
			}, func() error {
				_, _ = fmt.Fprintf(g.Out, "Refreshed access token for @%s (%s)\n", sess.Username, formatExpiry(newAccess))
				return nil
			})
		},
	}
}

func newAuthStatusCmd(g *GlobalOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show local Beli session status",
		RunE: func(_ *cobra.Command, _ []string) error {
			store, err := g.sessionStore()
			if err != nil {
				return err
			}
			sess, err := store.Load()
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return g.emit("auth.status", map[string]any{
						"authenticated": false,
						"session_file":  store.Path,
					}, func() error {
						_, _ = fmt.Fprintf(g.Out, "Not logged in (no session at %s)\n", store.Path)
						return nil
					})
				}
				return err
			}

			status := map[string]any{
				"authenticated": !auth.IsExpired(sess.RefreshToken, 0) || !auth.IsExpired(sess.AccessToken, 0),
				"user_id":       sess.UserID,
				"username":      sess.Username,
				"access_token":  formatExpiry(sess.AccessToken),
				"refresh_token": formatExpiry(sess.RefreshToken),
				"session_file":  store.Path,
			}
			return g.emit("auth.status", status, func() error {
				_, _ = fmt.Fprintf(g.Out, "User:          @%s (%s)\nAccess token:  %s\nRefresh token: %s\nSession file:  %s\n",
					sess.Username, sess.UserID, status["access_token"], status["refresh_token"], store.Path)
				return nil
			})
		},
	}
}

func newAuthLogoutCmd(g *GlobalOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Delete the locally stored Beli session",
		RunE: func(_ *cobra.Command, _ []string) error {
			store, err := g.sessionStore()
			if err != nil {
				return err
			}
			if err := store.Delete(); err != nil {
				return err
			}
			return g.emit("auth.logout", map[string]any{
				"logged_out":   true,
				"session_file": store.Path,
			}, func() error {
				_, _ = fmt.Fprintf(g.Out, "Removed session at %s\n", store.Path)
				return nil
			})
		},
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
