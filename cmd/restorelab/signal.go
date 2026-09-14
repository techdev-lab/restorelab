package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// signalContext returns a context that is cancelled when the
// process receives SIGINT (Ctrl+C) or SIGTERM (docker stop,
// systemd stop). It is a package-level variable so tests can
// replace it with a controllable version.
var signalContext = func() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(
		context.Background(),
		os.Interrupt,    // SIGINT  (Ctrl+C)
		syscall.SIGTERM, // SIGTERM (docker stop, systemd stop)
	)
}

// rootContext returns a context that:
//   - is cancelled when the process receives SIGINT or SIGTERM
//   - is cancelled after the given timeout
//   - propagates both cancellations to children
//
// The returned cancel function should be deferred by the caller.
// Calling it multiple times is safe.
//
// The workflow's deferred cleanup uses context.Background()
// explicitly, so resources are released even when this context
// has been cancelled.
func rootContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	signalCtx, stopSignals := signalContext()
	ctx, cancelTimeout := context.WithTimeout(signalCtx, timeout)
	cancel := func() {
		cancelTimeout()
		stopSignals()
	}
	return ctx, cancel
}
