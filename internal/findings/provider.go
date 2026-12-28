package findings

import (
	"fmt"
	"sort"
	"strings"

	"github.com/pgrundev/pgbot/internal/model"
	"github.com/pgrundev/pgbot/internal/providers"
)

const (
	lfcHitWarn           = 0.90
	clusterSizeWarnFrac  = 0.80
	clusterSizeCritFrac  = 0.95
	computeReplaceMinIDs = 3
)

func settingsNotDurable(c *model.Context, add func(model.Finding)) {
	p := providers.For(c.Server.Provider)
	if p.SettingsLayer.ConfFile || p.SettingsLayer.AlterSystem || !p.SettingsLayer.AlterDBRole {
		return
	}
	if c.Settings == nil || len(c.Settings.Sources) == 0 {
		return
	}
	var ev []string
	for name, src := range c.Settings.Sources {
		if src == "session" || src == "client" {
			ev = append(ev, name+" source="+src)
		}
	}
	if len(ev) == 0 {
		return
	}
	sort.Strings(ev)
	add(model.Finding{
		ID: "settings_not_durable", Severity: model.SeverityInfo,
		Title:       fmt.Sprintf("%d tuning GUC(s) are session-scoped and will not survive a compute swap", len(ev)),
		Detail:      "On this provider, only ALTER DATABASE / ALTER ROLE settings persist across compute replacements. A session or client source is lost on the next suspend.",
		Evidence:    ev,
		Remediation: "Re-apply with ALTER DATABASE " + providers.QuoteIdent(c.Server.Database) + " SET … so the setting survives compute swaps.",
		Impact:      impact(model.DimRisk, 20, "non-durable GUC", "pg_settings.source in (session, client) on an AlterDBRole-only provider"),
		Confidence:  0.8,
	})
}

func neonFindings(c *model.Context, add func(model.Finding)) {
	if c.Server.Provider != "neon" || c.Neon == nil || c.Neon.Exactness == model.ExactnessUnavailable {
		return
	}
	n := c.Neon
	if n.LFCHitRatio != nil && *n.LFCHitRatio < lfcHitWarn {
		add(model.Finding{
			ID: "lfc_hit_low", Severity: model.SeverityWarn,
			Title:       fmt.Sprintf("Local File Cache hit ratio %.1f%% — working set misses Neon cache", *n.LFCHitRatio*100),
			Detail:      "This is Neon's Local File Cache, not shared_buffers. A low LFC hit ratio means getpage traffic to the pageserver; raising compute size (more RAM for LFC) is the lever, not shared_buffers.",
			Remediation: "Increase compute size so more of the working set fits in LFC, or reduce the working set. Do not raise shared_buffers — it is not the cache that matters here.",
			Impact:      impact(model.DimLatency, 55, fmt.Sprintf("LFC hit %.1f%%", *n.LFCHitRatio*100), "neon.neon_perf_counters LFC hit ratio"),
			Confidence:  0.7,
		})
	}
	if n.MaxClusterBytes > 0 && n.DBSizeBytes > 0 {
		frac := float64(n.DBSizeBytes) / float64(n.MaxClusterBytes)
		if frac >= clusterSizeWarnFrac {
			sev := model.SeverityWarn
			if frac >= clusterSizeCritFrac {
				sev = model.SeverityCritical
			}
			add(model.Finding{
				ID: "cluster_size_high", Severity: sev,
				Title:       fmt.Sprintf("Project size is %.0f%% of neon.max_cluster_size", frac*100),
				Detail:      "neon.max_cluster_size is in 8 KiB pages. Writes start failing when the project reaches the limit; this is branch/project storage, not compute RAM.",
				Evidence:    []string{fmt.Sprintf("%s used of %s limit", humanBytes(n.DBSizeBytes), humanBytes(n.MaxClusterBytes))},
				Remediation: "Drop unused branches, vacuum/truncate bloat, or raise the project's size limit in the Neon console.",
				Impact:      impact(model.DimStorage, frac*80, fmt.Sprintf("%.0f%% of cluster size", frac*100), "pg_database_size vs neon.max_cluster_size (8 KiB pages)"),
				Confidence:  0.85,
			})
		}
	}
	if len(n.DeprecatedExtensions) > 0 && len(c.Server.Extensions) > 0 {
		installed := map[string]bool{}
		for _, e := range c.Server.Extensions {
			installed[strings.ToLower(e)] = true
		}
		var hit []string
		for _, d := range n.DeprecatedExtensions {
			if installed[strings.ToLower(d)] {
				hit = append(hit, d)
			}
		}
		if len(hit) > 0 {
			add(model.Finding{
				ID: "deprecated_extension", Severity: model.SeverityInfo,
				Title:       fmt.Sprintf("Deprecated Neon extension(s) installed: %s", strings.Join(hit, ", ")),
				Detail:      "neon.deprecated_extensions lists extensions Neon is retiring. Plan a migration before they are removed from the image.",
				Evidence:    hit,
				Objects:     hit,
				Remediation: "Follow Neon's migration notes for each listed extension and DROP EXTENSION once unused.",
				Impact:      impact(model.DimRisk, 25, "deprecated extension", "intersection of neon.deprecated_extensions and pg_extension"),
				Confidence:  0.9,
			})
		}
	}
	ids := uniqueNonEmpty(append([]string{n.ComputeID}, n.PriorComputeIDs...))
	if len(ids) < computeReplaceMinIDs {
		return
	}
	snaps, cold := n.HistorySnapshots, n.HistoryColdStarts
	observer := snaps >= computeReplaceMinIDs && len(ids) == snaps && cold == snaps
	ev := append([]string{}, ids...)
	if snaps > 0 {
		ev = append(ev, fmt.Sprintf("%d/%d stored snapshots were cold starts", cold, snaps))
	}
	f := model.Finding{
		ID: "compute_replaced", Severity: model.SeverityInfo,
		Evidence:   ev,
		Impact:     impact(model.DimObservability, 20, "compute churn", "distinct neon.compute_id across recent snapshots"),
		Confidence: 0.7,
	}
	if observer {
		f.Title = fmt.Sprintf("pgbot woke this compute on all %d recent runs", snaps)
		f.Detail = "Each stored snapshot has a distinct neon.compute_id and was a cold start. The endpoint sleeps between inspects; this connection is what starts the compute. Sampled metrics will never capture application traffic on this schedule, and each run bills a Neon compute start."
		f.Remediation = "Inspect during application traffic, raise the scale-to-zero idle timeout, or keep a compute warm. --no-warm captures the boot sequence on purpose."
		f.Confidence = 0.85
		f.Impact.Estimate = "observer effect"
		f.Impact.Basis = "N distinct compute_id on N cold-start snapshots"
	} else {
		f.Title = fmt.Sprintf("Compute replaced %d times across recent snapshots", len(ids))
		f.Detail = "neon.compute_id changed across stored baselines. Frequent replacements mean scale-to-zero or compute resizes. If the wake is application traffic, users see multi-second cold starts; if it is pgbot, sampled rates describe the boot sequence."
		f.Remediation = "Align pgbot's schedule with application traffic, or inspect while the compute is already warm. Consider a scale-to-zero floor if the workload is latency-sensitive."
	}
	add(f)
}

func uniqueNonEmpty(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
