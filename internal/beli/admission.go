package beli

import (
	"context"
	"sync"
	"time"
)

const (
	defaultReadBurst = 4
	maxReadBurst     = 8
)

type admissionOutcome int

const (
	admissionNeutral admissionOutcome = iota
	admissionSuccess
	admissionThrottled
)

type adaptiveAdmission struct {
	mu            sync.Mutex
	limit         int
	inflight      int
	lastSoloStart time.Time
	changed       chan struct{}
}

func newAdaptiveAdmission() *adaptiveAdmission {
	return &adaptiveAdmission{
		limit:   defaultReadBurst,
		changed: make(chan struct{}),
	}
}

func (a *adaptiveAdmission) currentLimit() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.limit
}

func (a *adaptiveAdmission) broadcastLocked() {
	close(a.changed)
	a.changed = make(chan struct{})
}

func (a *adaptiveAdmission) acquire(ctx context.Context, minInterval time.Duration) (func(admissionOutcome), error) {
	for {
		a.mu.Lock()
		if a.inflight < a.limit {
			wait := time.Duration(0)
			if a.inflight == 0 && minInterval > 0 && !a.lastSoloStart.IsZero() {
				wait = time.Until(a.lastSoloStart.Add(minInterval))
			}
			if wait <= 0 {
				if a.inflight == 0 {
					a.lastSoloStart = time.Now()
				}
				a.inflight++
				a.mu.Unlock()
				return a.release, nil
			}
			a.mu.Unlock()

			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
			continue
		}

		changed := a.changed
		a.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-changed:
		}
	}
}

func (a *adaptiveAdmission) release(outcome admissionOutcome) {
	a.mu.Lock()
	if a.inflight > 0 {
		a.inflight--
	}
	switch outcome {
	case admissionSuccess:
		if a.limit < maxReadBurst {
			a.limit++
		}
	case admissionThrottled:
		a.limit = max(1, a.limit/2)
	}
	a.broadcastLocked()
	a.mu.Unlock()
}
