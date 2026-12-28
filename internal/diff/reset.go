package diff

import (
	"fmt"
	"strings"
	"time"

	"github.com/pgrundev/pgbot/internal/model"
)

// StatsResetBetween reports whether the cumulative statistics were lost between
// two snapshots: stats_reset moved, or a restart did not preserve them. Counter
// deltas are then fiction; gauges (sizes, connections, lag) stay comparable —
// see DropCounterDeltas. A restart that kept the statistics (a clean shutdown,
// or Neon's persisted pgstat file) is not a reset — see QueryDeltasUnreliable.
func StatsResetBetween(prev, cur *model.Context) string {
	if resetMoved(prev.Window.StatsResetAt, cur.Window.StatsResetAt) {
		return fmt.Sprintf("statistics reset %s ago (likely a compute restart or pg_stat_reset); no comparison available",
			hms(ageSince(cur, cur.Window.StatsResetAt)))
	}
	if restarted(prev, cur) && !statsSurvivedRestart(prev, cur) {
		return fmt.Sprintf("server restarted %s ago and its statistics are not known to have survived; no comparison available",
			hms(ageSince(cur, cur.Window.PostmasterStartAt)))
	}
	return ""
}

// QueryDeltasUnreliable reports a postmaster restart that kept the table
// statistics. pg_stat_statements typically does not survive one, so the caller
// should drop query.* deltas and keep the rest.
func QueryDeltasUnreliable(prev, cur *model.Context) string {
	if !restarted(prev, cur) || StatsResetBetween(prev, cur) != "" {
		return ""
	}
	return fmt.Sprintf("server restarted %s ago; pg_stat_statements reset, table stats persisted",
		hms(ageSince(cur, cur.Window.PostmasterStartAt)))
}

func restarted(prev, cur *model.Context) bool {
	p, c := prev.Window.PostmasterStartAt, cur.Window.PostmasterStartAt
	return p != nil && c != nil && c.After(*p)
}

// statsSurvivedRestart wants positive evidence: crash recovery discards the
// statistics and leaves stats_reset NULL, which on its own looks the same as a
// server whose statistics were never reset. Callers have ruled out resetMoved,
// so a non-NULL current value is the unchanged one. With no timestamp, the table
// counters decide: at least one was non-zero before and none went backwards.
func statsSurvivedRestart(prev, cur *model.Context) bool {
	if cur.Window.StatsResetAt != nil {
		return true
	}
	if prev.Window.StatsResetAt != nil || prev.Tables == nil || cur.Tables == nil {
		return false
	}
	before := map[string]model.TableStat{}
	for _, t := range prev.Tables.Top {
		before[t.Schema+"."+t.Name] = t
	}
	evidence := false
	for _, t := range cur.Tables.Top {
		b, ok := before[t.Schema+"."+t.Name]
		if !ok {
			continue
		}
		if t.SeqScans < b.SeqScans || t.IndexScans < b.IndexScans || t.Updates < b.Updates {
			return false
		}
		evidence = evidence || b.SeqScans+b.IndexScans+b.Updates > 0
	}
	return evidence
}

// DropQueryDeltas removes query.* changes so a compute recycle does not report
// every boot statement as query.new.
func DropQueryDeltas(d *model.Deltas) {
	dropDeltas(d, func(id string) bool { return strings.HasPrefix(id, "query.") })
}

// DropCounterDeltas removes every change derived from cumulative statistics,
// keeping the gauges that stay valid across a reset. dead_ratio counts: it comes
// from the statistics' tuple estimates, which a reset zeroes.
func DropCounterDeltas(d *model.Deltas) {
	dropDeltas(d, func(id string) bool {
		return strings.HasPrefix(id, "query.") || strings.HasPrefix(id, "table.") || strings.HasPrefix(id, "archiver.")
	})
}

func dropDeltas(d *model.Deltas, drop func(id string) bool) {
	if d == nil {
		return
	}
	kept := d.Changes[:0]
	for _, c := range d.Changes {
		if !drop(c.ID) {
			kept = append(kept, c)
		}
	}
	d.Changes = kept
}

// resetMoved reports a stats-reset event: cur appeared where prev had none, or
// cur is strictly later than prev.
func resetMoved(prev, cur *time.Time) bool {
	if cur == nil {
		return false // NULL after a crash is statsSurvivedRestart's job
	}
	return prev == nil || cur.After(*prev)
}

func ageSince(c *model.Context, at *time.Time) time.Duration {
	if at == nil {
		return 0
	}
	return c.CollectedAt.Sub(*at)
}

// hms formats a duration as H:MM:SS (or D d H:MM:SS past a day).
func hms(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int64(d.Seconds())
	days := total / 86400
	h := (total % 86400) / 3600
	m := (total % 3600) / 60
	s := total % 60
	if days > 0 {
		return fmt.Sprintf("%dd %02d:%02d:%02d", days, h, m, s)
	}
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}
