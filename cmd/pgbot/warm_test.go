package main

import (
	"testing"
	"time"
)

func TestDecideWarm(t *testing.T) {
	if d := decideWarm(inspectFlags{noWarm: true}, true, 5*time.Second); d != 0 {
		t.Errorf("--no-warm must skip, got %s", d)
	}
	if d := decideWarm(inspectFlags{profile: "schema"}, true, 5*time.Second); d != 0 {
		t.Errorf("schema profile must skip auto-warm, got %s", d)
	}
	if d := decideWarm(inspectFlags{warm: 45 * time.Second}, true, 5*time.Second); d != 45*time.Second {
		t.Errorf("--warm must win, got %s", d)
	}
	if d := decideWarm(inspectFlags{}, true, 8*time.Second); d != autoWarmDuration {
		t.Errorf("scale-to-zero wake must auto-hold %s, got %s", autoWarmDuration, d)
	}
	if d := decideWarm(inspectFlags{}, true, 5*time.Minute); d != 0 {
		t.Errorf("already-warm compute must not hold, got %s", d)
	}
	if d := decideWarm(inspectFlags{}, false, 8*time.Second); d != 0 {
		t.Errorf("non-scale-to-zero must not auto-hold, got %s", d)
	}
}
