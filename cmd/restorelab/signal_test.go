package main

import (
	"context"
	"testing"
	"time"
)

func TestRootContext_Timeout(t *testing.T) {
	ctx, cancel := rootContext(50 * time.Millisecond)
	defer cancel()

	select {
	case <-ctx.Done():
		// expected
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected context to timeout")
	}
	if ctx.Err() != context.DeadlineExceeded {
		t.Errorf("ctx.Err() = %v, want DeadlineExceeded", ctx.Err())
	}
}

func TestRootContext_ExplicitCancel(t *testing.T) {
	ctx, cancel := rootContext(10 * time.Second)
	cancel()

	select {
	case <-ctx.Done():
		// expected
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected context to cancel")
	}
}

func TestRootContext_SignalCancellation(t *testing.T) {
	// Replace the production signal source with a manually
	// controllable context so we can test cancellation without
	// sending real signals to the test process.
	original := signalContext
	t.Cleanup(func() { signalContext = original })

	signalCtx, signalCancel := context.WithCancel(context.Background())
	defer signalCancel()
	signalContext = func() (context.Context, context.CancelFunc) {
		return signalCtx, signalCancel
	}

	ctx, cancel := rootContext(10 * time.Second)
	defer cancel()

	// Simulate receiving a signal.
	signalCancel()

	select {
	case <-ctx.Done():
		// expected
	case <-time.After(500 * time.Millisecond):
		t.Fatal("signal cancellation did not propagate")
	}
}
