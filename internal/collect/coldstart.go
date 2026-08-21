package collect

import (
	"fmt"
	"time"

	"github.com/pgrundev/pgbot/internal/model"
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
		c.ColdStartReason = fmt.Sprintf("uptime %ds < %ds", c.Server.UptimeSeconds, coldStartUptimeSec)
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
	}
}
