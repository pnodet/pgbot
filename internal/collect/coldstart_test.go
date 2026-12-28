package collect

import (
	"strings"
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

func TestStampColdStart_observerNeon(t *testing.T) {
	hit := 0.42
	tps := 3.1
	c := &model.Context{
		Server: model.ServerInfo{Provider: "neon", UptimeSeconds: 8},
		Health: &model.Health{Section: model.Section{Exactness: model.ExactnessSampled}, TPS: &tps, CacheHitRatio: &hit},
	}
	stampColdStart(c)
	if !strings.Contains(c.ColdStartReason, "woken by pgbot") {
		t.Fatalf("neon short uptime must name the observer effect, got %q", c.ColdStartReason)
	}
	if c.Health.Exactness != model.ExactnessColdStart {
		t.Errorf("sampled health must become exactness=cold_start, got %q", c.Health.Exactness)
	}
}

func TestStampColdStart_statsWindow(t *testing.T) {
	age := int64(7)
	c := &model.Context{
		Server: model.ServerInfo{Provider: "neon", UptimeSeconds: 3600},
		Window: model.Window{WindowAgeSeconds: &age},
	}
	stampColdStart(c)
	if !c.ColdStart || !strings.Contains(c.ColdStartReason, "stats window") {
		t.Fatalf("7s stats window must stamp cold_start even with a long uptime, got %+v", c)
	}
	c = &model.Context{
		Server: model.ServerInfo{UptimeSeconds: 90 * 86400},
		Window: model.Window{WindowAgeSeconds: &age},
	}
	stampColdStart(c)
	if c.ColdStart {
		t.Error("pg_stat_reset() on a long-running self-hosted server is not a cold start")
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
