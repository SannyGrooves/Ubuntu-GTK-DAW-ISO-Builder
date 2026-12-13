package netretry

import (
	"context"
	"errors"
	"testing"
	"time"
)

func policy(slept *[]time.Duration) Policy {
	return Policy{Attempts: 4, Base: time.Second, Max: 3 * time.Second, Budget: 10 * time.Second,
		Sleep:  func(_ context.Context, d time.Duration) error { *slept = append(*slept, d); return nil },
		Jitter: func(n int64) int64 { return n }}
}

func TestBackoffAndSuccess(t *testing.T) {
	var slept []time.Duration
	n := 0
	err := policy(&slept).Do(context.Background(), func(a int) error {
		n++
		if a < 4 {
			return &RetryableError{Err: errors.New("x")}
		}
		return nil
	})
	if err != nil || n != 4 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if len(slept) != 3 || slept[0] != time.Second || slept[1] != 2*time.Second || slept[2] != 3*time.Second {
		t.Fatalf("waits %v (want 1s 2s 3s, capped)", slept)
	}
}

func TestNonRetryableStops(t *testing.T) {
	var slept []time.Duration
	bad := errors.New("bad")
	n := 0
	err := policy(&slept).Do(context.Background(), func(int) error { n++; return bad })
	if !errors.Is(err, bad) || n != 1 || len(slept) != 0 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestServerWaitAndBudget(t *testing.T) {
	var slept []time.Duration
	err := policy(&slept).Do(context.Background(), func(int) error {
		return &RetryableError{Err: errors.New("429"), After: 6 * time.Second}
	})
	if !errors.Is(err, ErrBudget) || len(slept) != 1 || slept[0] != 6*time.Second {
		t.Fatalf("err=%v waits=%v", err, slept)
	}
}

func TestAttemptsExhausted(t *testing.T) {
	var slept []time.Duration
	p := policy(&slept)
	p.Budget = 0
	last := &RetryableError{Err: errors.New("still down")}
	err := p.Do(context.Background(), func(int) error { return last })
	if !errors.Is(err, last) || len(slept) != 3 {
		t.Fatalf("err=%v waits=%v", err, slept)
	}
}

func TestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p := Policy{Attempts: 3, Base: time.Hour, Max: time.Hour}
	err := p.Do(ctx, func(int) error { return &RetryableError{Err: errors.New("x")} })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}
