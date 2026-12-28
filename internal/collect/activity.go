package collect

import (
	"context"
	_ "embed"
	"time"

	"github.com/pgrundev/pgbot/internal/conn"
	"github.com/pgrundev/pgbot/internal/model"
)

//go:embed sql/activity.sql
var sqlActivity string

//go:embed sql/activity_min.sql
var sqlActivityMin string

//go:embed sql/conn_breakdown.sql
var sqlConnBreakdown string

//go:embed sql/app_names.sql
var sqlAppNames string

// activity = a point-in-time read of pg_stat_activity.
type activityCollector struct{}

type activityRow struct {
	State         string  `db:"state"`
	WaitEventType string  `db:"wait_event_type"`
	N             int     `db:"n"`
	MaxXactAgeS   float64 `db:"max_xact_age_s"`
	MaxActiveAgeS float64 `db:"max_active_age_s"`
}

func (activityCollector) Name() string                     { return "activity" }
func (activityCollector) Kind() Kind                       { return KindGauge }
func (activityCollector) Available(conn.Capabilities) bool { return true }

type connRow struct {
	AppName  string `db:"app_name"`
	Username string `db:"username"`
	State    string `db:"state"`
	N        int    `db:"n"`
}

type avRow struct {
	Workers int     `db:"workers"`
	MaxAge  float64 `db:"max_age"`
}

type appRow struct {
	AppName string `db:"app_name"`
	N       int    `db:"n"`
}

type activitySample struct {
	Rows     []activityRow
	Conns    []connRow
	ByApp    []appRow
	AVWorker avRow
}

func (activityCollector) Sample(ctx context.Context, t *conn.Target, _ conn.Capabilities) (any, error) {
	rows, err := queryMany[activityRow](ctx, t, t.ExcludeSelf(sqlActivity))
	if err != nil {
		// Neon (and some PG17 builds) overflow int4 inside a timestamp/xid
		// extract on pg_stat_activity. Counts without ages still beat an
		// unavailable section.
		rows, err = queryMany[activityRow](ctx, t, t.ExcludeSelf(sqlActivityMin))
		if err != nil {
			return nil, err
		}
	}
	out := activitySample{Rows: rows}
	out.Conns, _ = queryMany[connRow](ctx, t, t.ExcludeSelf(sqlConnBreakdown)) // best-effort breakdown
	out.ByApp, _ = queryMany[appRow](ctx, t, t.ExcludeSelf(sqlAppNames))
	// Autovacuum worker count + longest-running worker (A19), best-effort.
	out.AVWorker, _ = queryOne[avRow](ctx, t, `SELECT count(*) FILTER (WHERE backend_type = 'autovacuum worker')::bigint AS workers,
		coalesce(max(extract(epoch FROM clock_timestamp()) - extract(epoch FROM xact_start)) FILTER (WHERE backend_type = 'autovacuum worker'), 0)::float8 AS max_age
		FROM pg_stat_activity`)
	return out, nil
}

func (activityCollector) Assemble(c *model.Context, _ conn.Capabilities, s sampled, _ time.Duration, _ Options) {
	as, ok := s.A.(activitySample)
	if s.Err != nil || !ok {
		c.Activity = &model.Activity{Section: unavail(s.Err, "pg_stat_activity unavailable")}
		return
	}
	rows := as.Rows
	act := &model.Activity{ByState: map[string]int{}, WaitEvents: map[string]int{}, Section: model.Section{Exactness: model.ExactnessScraped},
		AutovacuumWorkers: as.AVWorker.Workers, AutovacuumMaxAgeSec: round2(as.AVWorker.MaxAge)}
	for _, r := range as.Conns {
		act.Connections = append(act.Connections, model.ConnGroup{
			AppName: r.AppName, User: r.Username, State: r.State, Count: r.N,
		})
	}
	if len(as.ByApp) > 0 {
		act.ByApp = map[string]int{}
		for _, r := range as.ByApp {
			act.ByApp[r.AppName] += r.N
		}
	}
	for _, r := range rows {
		act.Total += r.N
		act.ByState[r.State] += r.N
		switch r.State {
		case "active":
			act.Active += r.N
		case "idle":
			act.Idle += r.N
		case "idle in transaction", "idle in transaction (aborted)":
			act.IdleInTransaction += r.N
		}
		if r.WaitEventType != "" {
			act.WaitEvents[r.WaitEventType] += r.N
			// "Waiting" means blocked on something inside the server (Lock, IO,
			// LWLock, …). An idle backend always shows wait_event_type='Client'
			// (ClientRead: waiting for the app to send the next query) — counting
			// it would make every idle connection "waiting" (PR#1).
			if r.WaitEventType != "Client" {
				act.Waiting += r.N
			}
		}
		if r.MaxXactAgeS > act.LongestXactSec {
			act.LongestXactSec = round2(r.MaxXactAgeS)
		}
		if r.MaxActiveAgeS > act.LongestActiveSec {
			act.LongestActiveSec = round2(r.MaxActiveAgeS)
		}
	}
	if len(act.WaitEvents) == 0 {
		act.WaitEvents = nil
	}
	c.Activity = act
}
