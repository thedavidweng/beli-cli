package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"sync"
	"text/tabwriter"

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

func runFanout(tasks ...func()) {
	var wg sync.WaitGroup
	wg.Add(len(tasks))
	for _, task := range tasks {
		go func() {
			defer wg.Done()
			task()
		}()
	}
	wg.Wait()
}

func printTable(w io.Writer, header string, rows func(*tabwriter.Writer)) error {
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	if header != "" {
		_, _ = fmt.Fprintln(tw, header)
	}
	rows(tw)
	return tw.Flush()
}
