// Package netretry is the shared retry policy for network calls (section 12): exponential
// backoff with full jitter and a hard cap on attempts and total time. Callers decide what is
// retryable; Retry-After and rate-limit reset times from the server win over the backoff.
package netretry

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"
)

// Policy is a retry policy.
type Policy struct {
	Attempts int                                              // total attempts, at least 1
	Base     time.Duration                                    // first backoff
	Max      time.Duration                                    // cap per wait
	Budget   time.Duration                                    // cap on all waiting
	Sleep    func(ctx context.Context, d time.Duration) error // tests replace it
	Jitter   func(n int64) int64                              // tests replace it
}

// Default is 4 attempts, 1 s base, 30 s cap, 2 minutes budget.
func Default() Policy {
	return Policy{Attempts: 4, Base: time.Second, Max: 30 * time.Second, Budget: 2 * time.Minute}
}

// RetryableError marks an error that may succeed on retry; After, when set, is the server's wait.
type RetryableError struct {
	Err   error
	After time.Duration
}

func (e *RetryableError) Error() string { return e.Err.Error() }
func (e *RetryableError) Unwrap() error { return e.Err }

// ErrBudget is returned when the next wait would exceed the budget.
var ErrBudget = errors.New("retry budget exhausted")

// Do calls f until it succeeds, returns a non-retryable error, or the policy runs out.
func (p Policy) Do(ctx context.Context, f func(attempt int) error) error {
	if p.Attempts < 1 {
		p.Attempts = 1
	}
	sleep := p.Sleep
	if sleep == nil {
		sleep = func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		}
	}
	jitter := p.Jitter
	if jitter == nil {
		jitter = func(n int64) int64 {
			if n <= 0 {
				return 0
			}
			return rand.Int64N(n)
		}
	}
	var waited time.Duration
	var err error
	for a := 1; a <= p.Attempts; a++ {
		err = f(a)
		var re *RetryableError
		if err == nil || !errors.As(err, &re) || a == p.Attempts {
			return err
		}
		d := re.After
		if d <= 0 {
			back := p.Base << (a - 1)
			if back > p.Max || back <= 0 {
				back = p.Max
			}
			d = time.Duration(jitter(int64(back)))
		}
		if p.Budget > 0 && waited+d > p.Budget {
			return errors.Join(err, ErrBudget)
		}
		waited += d
		if e := sleep(ctx, d); e != nil {
			return e
		}
	}
	return err
}
