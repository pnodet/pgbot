package collect

import (
	"context"
	"encoding/json"
	"strconv"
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
	MaxCluster string `db:"max_cluster"`
	Deprecated string `db:"deprecated"`
	DBSize     int64  `db:"db_size"`
	LFCJSON    string `db:"lfc_json"`
}

func (neonCollector) Sample(ctx context.Context, t *conn.Target, _ conn.Capabilities) (any, error) {
	row, err := queryOne[neonRow](ctx, t, `
		SELECT coalesce(current_setting('neon.compute_id', true), '') AS compute_id,
		       coalesce(current_setting('neon.max_cluster_size', true), '0') AS max_cluster,
		       coalesce(current_setting('neon.deprecated_extensions', true), '') AS deprecated,
		       pg_database_size(current_database())::bigint AS db_size,
		       '' AS lfc_json`)
	if err != nil {
		return nil, err
	}
	// Best-effort LFC: the live relation shape varies; jsonb is schema-flexible.
	if raw, lerr := scalar[string](ctx, t, `
		SELECT coalesce((SELECT jsonb_agg(to_jsonb(c)) FROM neon.neon_perf_counters c)::text, '')`); lerr == nil {
		row.LFCJSON = raw
	}
	return row, nil
}

func (neonCollector) Assemble(c *model.Context, _ conn.Capabilities, s sampled, _ time.Duration, _ Options) {
	row, ok := s.A.(neonRow)
	if s.Err != nil || !ok {
		c.Neon = &model.NeonStatus{Section: unavail(s.Err, "neon metrics unavailable")}
		return
	}
	n := &model.NeonStatus{
		Section:     model.Section{Exactness: model.ExactnessScraped},
		ComputeID:   row.ComputeID,
		DBSizeBytes: row.DBSize,
	}
	// neon.max_cluster_size is in 8 KiB pages (16777216 → 128 GiB). Documented
	// assumption matching Neon's own conversion.
	if pages, err := strconv.ParseInt(strings.TrimSpace(row.MaxCluster), 10, 64); err == nil && pages > 0 {
		n.MaxClusterBytes = pages * 8192
	}
	if row.Deprecated != "" {
		for _, e := range strings.Split(row.Deprecated, ",") {
			e = strings.TrimSpace(e)
			if e != "" {
				n.DeprecatedExtensions = append(n.DeprecatedExtensions, e)
			}
		}
	}
	parseLFC(n, row.LFCJSON)
	c.Neon = n
}

func parseLFC(n *model.NeonStatus, raw string) {
	if strings.TrimSpace(raw) == "" || raw == "null" {
		return
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return
	}
	hits, misses := 0.0, 0.0
	var p50, p99 *float64
	for _, r := range rows {
		keys := map[string]float64{}
		for k, v := range r {
			switch x := v.(type) {
			case float64:
				keys[strings.ToLower(k)] = x
			case json.Number:
				f, _ := x.Float64()
				keys[strings.ToLower(k)] = f
			case string:
				f, err := strconv.ParseFloat(x, 64)
				if err == nil {
					keys[strings.ToLower(k)] = f
				}
			}
		}
		metric := firstString(r, "metric", "name", "counter")
		ml := strings.ToLower(metric)
		val := firstFloat(keys, "value", "val", "count")
		switch {
		case strings.Contains(ml, "lfc") && strings.Contains(ml, "hit") && !strings.Contains(ml, "ratio"):
			hits += val
		case strings.Contains(ml, "file_cache") && strings.Contains(ml, "hit"):
			hits += val
		case strings.Contains(ml, "lfc") && strings.Contains(ml, "miss"):
			misses += val
		case strings.Contains(ml, "file_cache") && strings.Contains(ml, "miss"):
			misses += val
		case strings.Contains(ml, "hit_ratio") || strings.Contains(ml, "lfc_hit"):
			v := val
			if v > 1 {
				v = v / 100
			}
			n.LFCHitRatio = &v
		case strings.Contains(ml, "getpage") && (strings.Contains(ml, "p50") || strings.Contains(ml, "50")):
			v := val
			p50 = &v
		case strings.Contains(ml, "getpage") && (strings.Contains(ml, "p99") || strings.Contains(ml, "99")):
			v := val
			p99 = &v
		}
	}
	if n.LFCHitRatio == nil && hits+misses > 0 {
		r := hits / (hits + misses)
		n.LFCHitRatio = &r
	}
	n.GetpageP50Ms = p50
	n.GetpageP99Ms = p99
}

func firstString(m map[string]any, names ...string) string {
	for _, n := range names {
		if v, ok := m[n]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
	}
	return ""
}

func firstFloat(m map[string]float64, names ...string) float64 {
	for _, n := range names {
		if v, ok := m[n]; ok {
			return v
		}
	}
	return 0
}
