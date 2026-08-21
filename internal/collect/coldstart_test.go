package collect

import (
	"testing"
	"time"

	"github.com/pgrundev/pgbot/internal/model"
)

func TestStampColdStart_uptime(t *testing.T) {
	c := &model.Context{Server: model.ServerInfo{UptimeSeconds: 12}}
	stampColdStart(c)
	if !c.ColdStart || c.ColdStartReason == "" {
		t.Fatalf("uptime 12s must stamp cold_start, got %+v", c)
	}
	c = &model.Context{Server: model.ServerInfo{UptimeSeconds: 3600}}
	stampColdStart(c)
	if c.ColdStart {
		t.Error("uptime 1h must not be a cold start")
	}
}

func TestStampColdStart_postmasterInWindow(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 5, 0, time.UTC)
	start := now.Add(-2 * time.Second)
	c := &model.Context{
		CollectedAt: now,
		Window:      model.Window{SampleSeconds: 5, PostmasterStartAt: &start},
		Server:      model.ServerInfo{UptimeSeconds: 90},
	}
	stampColdStart(c)
	if !c.ColdStart {
		t.Error("postmaster started during the sample window must stamp cold_start")
	}
}
