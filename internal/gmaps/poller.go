package gmaps

import (
	"context"
	"time"
)

const (
	initialPollBackoff = 100 * time.Millisecond
	maxPollBackoff     = 600 * time.Millisecond
)

type pollTiming struct {
	timeout     time.Duration
	maxAttempts int
}

func pollAdaptive[T any](ctx context.Context, drv Driver, timing pollTiming, probe func(context.Context) (T, bool)) (value T, ok bool, err error) {
	probeCtx, cancel := context.WithTimeout(ctx, timing.timeout)
	defer cancel()

	started := time.Now()
	backoff := initialPollBackoff
	for attempt := 0; attempt < timing.maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return value, false, err
		}
		if time.Since(started) >= timing.timeout {
			break
		}
		if value, ok = probe(probeCtx); ok {
			if time.Since(started) < timing.timeout {
				return value, true, nil
			}
			return value, false, nil
		}
		if attempt+1 >= timing.maxAttempts {
			break
		}
		remaining := timing.timeout - time.Since(started)
		if remaining <= 0 {
			break
		}
		sleepFor := backoff
		if sleepFor > remaining {
			sleepFor = remaining
		}
		if err := drv.Sleep(ctx, sleepFor); err != nil {
			return value, false, err
		}
		backoff *= 2
		if backoff > maxPollBackoff {
			backoff = maxPollBackoff
		}
	}
	return value, false, nil
}
