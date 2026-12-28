package collect

import (
	"context"
	"strings"
	"time"

	"github.com/pgrundev/pgbot/internal/conn"
	"github.com/pgrundev/pgbot/internal/model"
)

// neonCollector reads Neon-only signals: compute identity, cluster size quota,
// Local File Cache hit ratio, deprecated extensions. Skipped on every other
// provider. All SQL — no Neon API.
type neonCollector struct{}

func (neonCollector) Name() string { return "neon" }
func (neonCollector) Kind() Kind   { return KindGauge }
func (neonCollector) Available(caps conn.Capabilities) bool {
	return caps.Provider == conn.ProviderNeon
}

type neonRow struct {
	ComputeID  string `db:"compute_id"`
	MaxCluster int64  `db:"max_cluster"`
	Deprecated string `db:"deprecated"`
	Size       int64  `db:"size"`
}

type lfcRow struct {
	Hits   *int64 `db:"hits"`
	Misses *int64 `db:"misses"`
}

type neonSample struct {
	neonRow
	LFC lfcRow
}

// The limit covers the whole cluster, so every database counts — not just the
// connected one. pg_database_size() raises without CONNECT or
// pg_read_all_stats, so databases this role can't size are skipped.
// neon.max_cluster_size is GUC_UNIT_MB: current_setting() renders it with its
// unit ("16TB") and pg_size_bytes() reads that back; -1 means no limit.
const sqlNeon = `
	SELECT coalesce(current_setting('neon.compute_id', true), '') AS compute_id,
	       coalesce(pg_size_bytes(nullif(current_setting('neon.max_cluster_size', true), '')), 0) AS max_cluster,
	       coalesce(current_setting('neon.deprecated_extensions', true), '') AS deprecated,
	       (SELECT coalesce(sum(CASE WHEN pg_has_role('pg_read_all_stats', 'USAGE')
	                                   OR has_database_privilege(oid, 'CONNECT')
	                                 THEN pg_database_size(oid) END), 0)
	          FROM pg_database)::bigint AS size`

func (neonCollector) Sample(ctx context.Context, t *conn.Target, caps conn.Capabilities) (any, error) {
	row, err := queryOne[neonRow](ctx, t, sqlNeon)
	if err != nil {
		return nil, err
	}
	out := neonSample{neonRow: row}
	// Best-effort: the view exists only where the neon extension is installed.
	// neon_perf_counters won't do — it has file_cache_hits_total but no misses.
	if caps.ExtensionSchema("neon") != "" {
		out.LFC, _ = queryOne[lfcRow](ctx, t, `SELECT file_cache_hits AS hits, file_cache_misses AS misses FROM `+
			caps.ExtObject("neon", "neon_stat_file_cache"))
	}
	return out, nil
}

func (neonCollector) Assemble(c *model.Context, _ conn.Capabilities, s sampled, _ time.Duration, _ Options) {
	row, ok := s.A.(neonSample)
	if s.Err != nil || !ok {
		c.Neon = &model.NeonStatus{Section: unavail(s.Err, "neon metrics unavailable")}
		return
	}
	n := &model.NeonStatus{
		Section:          model.Section{Exactness: model.ExactnessScraped},
		ComputeID:        row.ComputeID,
		ClusterSizeBytes: row.Size,
		MaxClusterBytes:  max(row.MaxCluster, 0),
		LFCHitRatio:      row.LFC.ratio(),
	}
	for _, e := range strings.Split(row.Deprecated, ",") {
		if e = strings.TrimSpace(e); e != "" {
			n.DeprecatedExtensions = append(n.DeprecatedExtensions, e)
		}
	}
	c.Neon = n
}

// ratio is nil unless both counters were read: a missing miss count must not
// pass for a perfect cache.
func (r lfcRow) ratio() *float64 {
	if r.Hits == nil || r.Misses == nil || *r.Hits+*r.Misses <= 0 {
		return nil
	}
	v := float64(*r.Hits) / float64(*r.Hits+*r.Misses)
	return &v
}
