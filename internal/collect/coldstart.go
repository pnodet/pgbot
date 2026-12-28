package collect

import (
	"fmt"
	"time"

	"github.com/pgrundev/pgbot/internal/model"
	"github.com/pgrundev/pgbot/internal/providers"
)

const coldStartUptimeSec = 60

// stampColdStart marks a Context whose sample window is dominated by the
// compute waking (uptime < 1 minute, or postmaster started during the window).
func stampColdStart(c *model.Context) {
	if c == nil {
		return
	}
	if c.Server.UptimeSeconds > 0 && c.Server.UptimeSeconds < coldStartUptimeSec {
		c.ColdStart = true
		if r := observerWakeReason(c); r != "" {
			c.ColdStartReason = r
		} else {
			c.ColdStartReason = fmt.Sprintf("uptime %ds < %ds", c.Server.UptimeSeconds, coldStartUptimeSec)
		}
		markSampledColdStart(c)
		return
	}
	// The header's "Ns window" is stats-reset age, not postmaster uptime. On a
	// just-woken Neon compute, stats_reset is ~seconds ago while
	// pg_postmaster_start_time() can be missing or older than the sample; treat
	// a young stats window as a cold start so sampled findings (rollback ratio
	// from ALTER EXTENSION neon UPDATE / health checks) do not fire. Elsewhere a
	// young window is just someone's pg_stat_reset() on a live server.
	if p := providers.For(c.Server.Provider); p != nil && p.ScaleToZero && c.Window.WindowAgeSeconds != nil && *c.Window.WindowAgeSeconds < coldStartUptimeSec {
		c.ColdStart = true
		c.ColdStartReason = fmt.Sprintf("stats window %ds < %ds", *c.Window.WindowAgeSeconds, coldStartUptimeSec)
		markSampledColdStart(c)
		return
	}
	if c.Window.PostmasterStartAt == nil || c.Window.SampleSeconds <= 0 {
		return
	}
	start := *c.Window.PostmasterStartAt
	windowStart := c.CollectedAt.Add(-time.Duration(c.Window.SampleSeconds * float64(time.Second)))
	if !start.Before(windowStart) && !start.After(c.CollectedAt) {
		c.ColdStart = true
		c.ColdStartReason = "postmaster started during the sample window"
		markSampledColdStart(c)
	}
}

func observerWakeReason(c *model.Context) string {
	p := providers.For(c.Server.Provider)
	if p == nil || !p.ScaleToZero {
		return ""
	}
	return fmt.Sprintf("this %s compute was woken by pgbot (uptime %ds ≈ this connection); sampled metrics reflect the boot sequence",
		p.Name, c.Server.UptimeSeconds)
}

// markSampledColdStart relabels sampled sections so a consumer can ignore boot
// TPS / rollback / cache-hit instead of treating them as load.
func markSampledColdStart(c *model.Context) {
	relabel := func(s *model.Section) {
		if s == nil {
			return
		}
		if s.Exactness == model.ExactnessSampled {
			s.Exactness = model.ExactnessColdStart
			if s.Reason == "" {
				s.Reason = c.ColdStartReason
			}
		}
	}
	if c.Health != nil {
		relabel(&c.Health.Section)
	}
	if c.WAL != nil {
		relabel(&c.WAL.Section)
	}
	if c.IO != nil {
		relabel(&c.IO.Section)
	}
}
