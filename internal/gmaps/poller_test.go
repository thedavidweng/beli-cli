package gmaps

import (
	"context"
	"errors"
	"testing"
	"time"
)

type pollTestDriver struct {
	*fakeDriver
	sleeps    []time.Duration
	realSleep bool
}

func (d *pollTestDriver) Sleep(ctx context.Context, dur time.Duration) error {
	d.sleeps = append(d.sleeps, dur)
	if !d.realSleep {
		return nil
	}
	t := time.NewTimer(dur)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func TestPollAdaptiveProbesBeforeSleeping(t *testing.T) {
	drv := &pollTestDriver{fakeDriver: &fakeDriver{}}
	probes := 0
	value, ok, err := pollAdaptive(context.Background(), drv, pollTiming{timeout: time.Second, maxAttempts: 3}, func(context.Context) (int, bool) {
		probes++
		return 42, true
	})
	if err != nil || !ok || value != 42 || probes != 1 {
		t.Fatalf("unexpected immediate probe result: value=%d ok=%v err=%v probes=%d", value, ok, err, probes)
	}
	if len(drv.sleeps) != 0 {
		t.Fatalf("immediate-ready probe requested sleeps: %v", drv.sleeps)
	}
}

func TestPollAdaptiveBackoffSequence(t *testing.T) {
	drv := &pollTestDriver{fakeDriver: &fakeDriver{}}
	_, ok, err := pollAdaptive(context.Background(), drv, pollTiming{timeout: 5 * time.Second, maxAttempts: 6}, func(context.Context) (bool, bool) {
		return false, false
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("never-ready probe unexpectedly succeeded")
	}
	want := []time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond, 600 * time.Millisecond, 600 * time.Millisecond}
	if len(drv.sleeps) != len(want) {
		t.Fatalf("got sleeps %v, want %v", drv.sleeps, want)
	}
	for i := range want {
		if drv.sleeps[i] != want[i] {
			t.Fatalf("got sleeps %v, want %v", drv.sleeps, want)
		}
	}
}

func TestPollAdaptiveStrictDeadline(t *testing.T) {
	drv := &pollTestDriver{fakeDriver: &fakeDriver{}, realSleep: true}
	started := time.Now()
	_, ok, err := pollAdaptive(context.Background(), drv, pollTiming{timeout: 160 * time.Millisecond, maxAttempts: 10}, func(context.Context) (bool, bool) {
		return false, false
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("never-ready probe unexpectedly succeeded")
	}
	if elapsed := time.Since(started); elapsed > 220*time.Millisecond {
		t.Fatalf("polling exceeded deadline: %s", elapsed)
	}
	var requested time.Duration
	for _, sleep := range drv.sleeps {
		requested += sleep
	}
	if requested > 160*time.Millisecond {
		t.Fatalf("requested sleep budget %s exceeds deadline", requested)
	}
}

func TestPollAdaptiveContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	drv := &pollTestDriver{fakeDriver: &fakeDriver{}}
	_, _, err := pollAdaptive(ctx, drv, pollTiming{timeout: time.Second, maxAttempts: 2}, func(context.Context) (bool, bool) {
		return false, false
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestPollAdaptiveProbeUsesStageDeadline(t *testing.T) {
	drv := &pollTestDriver{fakeDriver: &fakeDriver{}}
	var probeDeadline time.Time
	var hasDeadline bool
	_, _, err := pollAdaptive(context.Background(), drv, pollTiming{timeout: 150 * time.Millisecond, maxAttempts: 1}, func(ctx context.Context) (bool, bool) {
		probeDeadline, hasDeadline = ctx.Deadline()
		return false, false
	})
	if err != nil {
		t.Fatal(err)
	}
	if !hasDeadline {
		t.Fatal("probe context had no stage deadline")
	}
	if until := time.Until(probeDeadline); until > 150*time.Millisecond {
		t.Fatalf("probe deadline is too late: %s", until)
	}
}
