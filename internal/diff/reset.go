package diff

import (
	"fmt"
	"strings"
	"time"

	"github.com/pgrundev/pgbot/internal/model"
)

// StatsResetBetween reports whether pg_stat_database.stats_reset moved between
// snapshots. When it did, every cumulative counter (tables, pgss, archiver) is
// fiction and the caller must suppress the whole Deltas section. A postmaster
// restart alone is not this: on Neon the pgstat file survives compute replace
// and table counters stay comparable — see QueryDeltasUnreliable.
func StatsResetBetween(prev, cur *model.Context) string {
	if resetMoved(prev.Window.StatsResetAt, cur.Window.StatsResetAt) {
		return fmt.Sprintf("statistics reset %s ago (likely a compute restart or pg_stat_reset); no comparison available",
			hms(ageSince(cur, cur.Window.StatsResetAt)))
	}
	return ""
}

// QueryDeltasUnreliable reports a postmaster restart where stats_reset did not
// move. Table / size / vacuum timestamps persist (Neon pgstat file); pg_stat_statements
// typically does not. Caller should drop query.* deltas and keep the rest.
func QueryDeltasUnreliable(prev, cur *model.Context) string {
	if StatsResetBetween(prev, cur) != "" {
		return ""
	}
	if prev.Window.PostmasterStartAt == nil || cur.Window.PostmasterStartAt == nil {
		return ""
	}
	if !cur.Window.PostmasterStartAt.After(*prev.Window.PostmasterStartAt) {
		return ""
	}
	return fmt.Sprintf("server restarted %s ago; pg_stat_statements reset, table stats persisted",
		hms(ageSince(cur, cur.Window.PostmasterStartAt)))
}

// DropQueryDeltas removes query.* changes so a compute recycle does not report
// every boot statement as query.new.
func DropQueryDeltas(d *model.Deltas) {
	if d == nil {
		return
	}
	kept := d.Changes[:0]
	for _, c := range d.Changes {
		if strings.HasPrefix(c.ID, "query.") {
			continue
		}
		kept = append(kept, c)
	}
	d.Changes = kept
}

// resetMoved reports a stats-reset event: cur appeared where prev had none, or
// cur is strictly later than prev.
func resetMoved(prev, cur *time.Time) bool {
	if cur == nil {
		return false // stats_reset never un-sets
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
