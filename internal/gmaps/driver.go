package gmaps

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

type Driver interface {
	Call(ctx context.Context, tool string, args, out any) error
	OpenURL(ctx context.Context, appName, rawURL string) error
	CopyClipboard(ctx context.Context, text string) error
	Sleep(ctx context.Context, d time.Duration) error
}

type CUADriver struct {
	Binary string
}

var cuaBufferPool = sync.Pool{
	New: func() any {
		return new(bytes.Buffer)
	},
}

func pooledCUABuffer() *bytes.Buffer {
	if buf, ok := cuaBufferPool.Get().(*bytes.Buffer); ok {
		return buf
	}
	return new(bytes.Buffer)
}

func NewCUADriver() (*CUADriver, error) {
	if runtime.GOOS != "darwin" {
		return nil, fmt.Errorf("experimental photo upload currently requires macOS (detected %s)", runtime.GOOS)
	}
	bin, err := exec.LookPath("cua-driver")
	if err != nil {
		return nil, errors.New("cua-driver not found on PATH; install cua-driver and grant macOS Accessibility permission first")
	}
	return &CUADriver{Binary: bin}, nil
}

func (c *CUADriver) Call(ctx context.Context, tool string, args, out any) error {
	rawArgs, err := json.Marshal(args)
	if err != nil {
		return fmt.Errorf("marshal %s args: %w", tool, err)
	}
	cmd := exec.CommandContext(ctx, c.Binary, "call", tool, string(rawArgs))
	stdout := pooledCUABuffer()
	stderr := pooledCUABuffer()
	stdout.Reset()
	stderr.Reset()
	defer func() {
		stdout.Reset()
		stderr.Reset()
		cuaBufferPool.Put(stdout)
		cuaBufferPool.Put(stderr)
	}()
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			return fmt.Errorf("cua-driver %s: %w", tool, err)
		}
		return fmt.Errorf("cua-driver %s: %s", tool, msg)
	}
	if out == nil {
		return nil
	}
	data := bytes.TrimSpace(stdout.Bytes())
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode %s response: %w", tool, err)
	}
	return nil
}

func (c *CUADriver) OpenURL(ctx context.Context, appName, rawURL string) error {
	return exec.CommandContext(ctx, "open", "-a", appName, rawURL).Run()
}

func (c *CUADriver) CopyClipboard(ctx context.Context, text string) error {
	cmd := exec.CommandContext(ctx, "pbcopy")
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func (c *CUADriver) Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
