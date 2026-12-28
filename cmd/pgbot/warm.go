package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/pgrundev/pgbot/internal/conn"
	"github.com/pgrundev/pgbot/internal/providers"
)

// On a scale-to-zero provider the inspect connection is what wakes the compute.
// Sampling immediately then measures the boot sequence. Default hold after a
// just-woken compute; --no-warm skips it (exactness: cold_start on sampled
// metrics). --warm[=45s] still sets an explicit hold.
const (
	autoWarmDuration = 90 * time.Second
	autoWarmUptime   = 60 * time.Second
	// Well below any scale-to-zero timeout.
	warmPingEvery = 5 * time.Second
)

func decideWarm(f inspectFlags, scaleToZero bool, uptime time.Duration) time.Duration {
	if f.noWarm || f.schemaProfile() {
		return 0
	}
	if f.warm > 0 {
		return f.warm
	}
	if scaleToZero && uptime > 0 && uptime < autoWarmUptime {
		return autoWarmDuration
	}
	return 0
}

// holdAfterConnect waits so a scale-to-zero wake is not the sample window.
// Uses the parent context (Ctrl-C), not the connect timeout. After a successful
// hold, f.warm is cleared so a later inspectOne in --all-databases does not wait
// again.
func holdAfterConnect(ctx context.Context, t *conn.Target, f *inspectFlags) error {
	if t == nil || f == nil {
		return nil
	}
	p := providers.For(string(t.Caps.Provider))
	var uptime time.Duration
	if !t.Caps.StartedAt.IsZero() {
		uptime = time.Since(t.Caps.StartedAt)
	}
	explicit := f.warm > 0
	hold := decideWarm(*f, p.ScaleToZero, uptime)
	if hold <= 0 {
		return nil
	}
	// gather / ask / indexes wrap work in a 30s budget. Auto-waiting 90s there
	// would always miss the deadline; stampColdStart still marks exactness.
	// inspect passes the process context (no deadline) so the wait runs.
	if deadline, ok := ctx.Deadline(); ok && !explicit {
		if time.Until(deadline) < hold+15*time.Second {
			return nil
		}
	}
	if explicit {
		fmt.Fprintf(os.Stderr, "pgbot: holding connection for %s (--warm); the compute stays billed-awake\n", hold)
	} else {
		fmt.Fprintf(os.Stderr, "pgbot: this %s compute was woken by this connection (uptime %s); holding %s so the sample is not the boot sequence (--no-warm to skip; billed-awake)\n",
			p.Name, uptime.Round(time.Second), hold)
	}
	if err := holdOpen(ctx, t, hold, warmPingEvery); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		fmt.Fprintln(os.Stderr, "pgbot: warm hold ended early: "+conn.RedactConnString(err.Error()))
	}
	f.warm = 0
	return nil
}

// holdOpen keeps one pool connection checked out for d and queries it every
// interval. The pool is lazy, so a plain sleep would leave no session open and
// the compute could suspend again mid-wait; an idle session does not count as
// activity either, hence the queries.
func holdOpen(ctx context.Context, t *conn.Target, d, every time.Duration) error {
	c, err := t.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer c.Release()
	done := time.After(d)
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if _, err := c.Exec(ctx, "SELECT 1"); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
			return nil
		case <-tick.C:
		}
	}
}
