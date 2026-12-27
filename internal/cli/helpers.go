package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/beli-cli/internal/beli"
)

func (g *GlobalOptions) withUser(ctx context.Context, override string) (*beli.Client, string, error) {
	client, sess, err := g.authenticatedClient()
	if err != nil {
		return nil, "", err
	}
	uid, err := g.resolveUserID(ctx, client, sess, override)
	if err != nil {
		return nil, "", err
	}
	return client, uid, nil
}

func (g *GlobalOptions) runUserQuery(cmd *cobra.Command, cmdName, userOverride string, fn func(context.Context, *beli.Client, string) (any, error)) error {
	client, uid, err := g.withUser(cmd.Context(), userOverride)
	if err != nil {
		return err
	}
	res, err := fn(cmd.Context(), client, uid)
	if err != nil {
		return err
	}
	return g.emit(cmdName, res, nil)
}

// businessTarget parses the business ID argument and resolves the default user.
func (g *GlobalOptions) businessTarget(cmd *cobra.Command, rawBusinessID string) (ctx context.Context, client *beli.Client, uid string, bizID int, err error) {
	ctx = cmd.Context()
	bizID, err = parseIntArg("business_id", rawBusinessID)
	if err != nil {
		return ctx, nil, "", 0, err
	}
	client, uid, err = g.withUser(ctx, "")
	if err != nil {
		return ctx, nil, "", 0, err
	}
	return ctx, client, uid, bizID, nil
}

func parseIntArg(name, raw string) (int, error) {
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %w", name, raw, err)
	}
	return v, nil
}

func humanPrinter(w io.Writer, format string, args ...any) func(any) error {
	return func(any) error {
		_, _ = fmt.Fprintf(w, format, args...)
		return nil
	}
}
