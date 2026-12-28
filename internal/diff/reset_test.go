package diff

import (
	"strings"
	"testing"
	"time"

	"github.com/pgrundev/pgbot/internal/model"
)

func at(t time.Time) *time.Time { return &t }

func TestStatsResetBetween(t *testing.T) {
	now := time.Date(2026, 8, 12, 10, 0, 0, 0, time.UTC)
	older := now.Add(-2 * time.Hour)
	newer := now.Add(-3 * time.Minute)

	prev := &model.Context{Window: model.Window{StatsResetAt: at(older), PostmasterStartAt: at(older)}}

	t.Run("stats_reset moved forward -> suppress", func(t *testing.T) {
		cur := &model.Context{CollectedAt: now, Window: model.Window{StatsResetAt: at(newer), PostmasterStartAt: at(older)}}
		r := StatsResetBetween(prev, cur)
		if r == "" || !strings.Contains(r, "statistics reset") {
			t.Fatalf("expected reset reason, got %q", r)
		}
		if !strings.Contains(r, "00:03:00") {
			t.Errorf("expected the 3-minute age in the reason, got %q", r)
		}
	})

	t.Run("postmaster restart without stats_reset -> query deltas only", func(t *testing.T) {
		cur := &model.Context{CollectedAt: now, Window: model.Window{StatsResetAt: at(older), PostmasterStartAt: at(newer)}}
		if r := StatsResetBetween(prev, cur); r != "" {
			t.Fatalf("table stats persisted — must not suppress all deltas, got %q", r)
		}
		if r := QueryDeltasUnreliable(prev, cur); !strings.Contains(r, "pg_stat_statements reset") {
			t.Fatalf("expected query-delta reason, got %q", r)
		}
	})

	t.Run("NULL stats_reset -> value (first reset) -> suppress", func(t *testing.T) {
		prevNoReset := &model.Context{Window: model.Window{PostmasterStartAt: at(older)}} // stats_reset NULL
		cur := &model.Context{CollectedAt: now, Window: model.Window{StatsResetAt: at(newer), PostmasterStartAt: at(older)}}
		if r := StatsResetBetween(prevNoReset, cur); !strings.Contains(r, "statistics reset") {
			t.Fatalf("NULL->value must be a reset, got %q", r)
		}
	})

	t.Run("no movement -> no suppression", func(t *testing.T) {
		cur := &model.Context{CollectedAt: now, Window: model.Window{StatsResetAt: at(older), PostmasterStartAt: at(older)}}
		if r := StatsResetBetween(prev, cur); r != "" {
			t.Errorf("expected no reset, got %q", r)
		}
	})

	t.Run("nil timestamps -> no false positive", func(t *testing.T) {
		cur := &model.Context{CollectedAt: now, Window: model.Window{}}
		if r := StatsResetBetween(&model.Context{Window: model.Window{}}, cur); r != "" {
			t.Errorf("nil windows must not signal a reset, got %q", r)
		}
	})
}

func TestHMS(t *testing.T) {
	if got := hms(3*time.Minute + 12*time.Second); got != "00:03:12" {
		t.Errorf("hms = %q, want 00:03:12", got)
	}
	if got := hms(25 * time.Hour); got != "1d 01:00:00" {
		t.Errorf("hms = %q, want 1d 01:00:00", got)
	}
}

func TestDropQueryDeltas(t *testing.T) {
	d := &model.Deltas{Changes: []model.Delta{
		{ID: "query.new", Subject: "q1"},
		{ID: "table.seq_scans", Subject: "public.t"},
		{ID: "query.mean_ms", Subject: "q2"},
	}}
	DropQueryDeltas(d)
	if len(d.Changes) != 1 || d.Changes[0].ID != "table.seq_scans" {
		t.Fatalf("kept %+v", d.Changes)
	}
}

func TestDropCounterDeltas_keepsGauges(t *testing.T) {
	d := &model.Deltas{Changes: []model.Delta{
		{ID: "query.new"}, {ID: "table.seq_scans"}, {ID: "table.dead_ratio"}, {ID: "archiver.failed_count"},
		{ID: "database.size_bytes"}, {ID: "health.connections"},
	}}
	DropCounterDeltas(d)
	if len(d.Changes) != 2 || d.Changes[0].ID != "database.size_bytes" || d.Changes[1].ID != "health.connections" {
		t.Fatalf("kept %+v", d.Changes)
	}
}

func TestStatsResetBetween_restartPersistence(t *testing.T) {
	now := time.Date(2026, 8, 12, 10, 0, 0, 0, time.UTC)
	older, newer := now.Add(-2*time.Hour), now.Add(-3*time.Minute)
	snap := func(started time.Time, reset *time.Time, seq int64) *model.Context {
		return &model.Context{
			CollectedAt: now,
			Window:      model.Window{PostmasterStartAt: at(started), StatsResetAt: reset},
			Tables:      &model.Tables{Top: []model.TableStat{{Schema: "public", Name: "t", SeqScans: seq}}},
		}
	}
	cases := []struct {
		name      string
		prev, cur *model.Context
		reset     bool
	}{
		{"crash wipes stats_reset to NULL", snap(older, at(older), 100), snap(newer, nil, 2), true},
		{"never reset, counters went backwards", snap(older, nil, 100), snap(newer, nil, 2), true},
		{"never reset, counters carried on", snap(older, nil, 100), snap(newer, nil, 105), false},
		{"never reset, nothing to judge by", snap(older, nil, 0), snap(newer, nil, 5), true},
		{"no restart, never reset", snap(older, nil, 100), snap(older, nil, 105), false},
	}
	for _, c := range cases {
		if got := StatsResetBetween(c.prev, c.cur) != ""; got != c.reset {
			t.Errorf("%s: reset = %v, want %v", c.name, got, c.reset)
		}
	}
}
