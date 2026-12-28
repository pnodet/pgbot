---
id: compute_replaced
severity: info
critical_when: ""
dimension: observability
object: cluster
scope: history
requires: [neon]
thresholds: []
related: [high_rollback_ratio]
---

# compute_replaced

**Severity:** info · **Dimension:** observability · **Object identity:** `cluster` (see [configuration](../configuration.md)) · **Requires:** Neon, a baseline store

## What pgbot observed

`neon.compute_id` took at least three distinct values across recent stored
snapshots. When every one of those snapshots was also a cold start (uptime
under 60 seconds) and the count of IDs equals the count of snapshots, the stronger
form fires: pgbot itself woke the compute on every run.

## Why it matters

This is a measurement problem, not a throughput problem. Sampled rates from a
just-woken compute describe pgbot connecting. If the 1:1 cold-start pattern
holds, the sample window will never capture application traffic on this
schedule, and each inspect bills a Neon compute start. If the wakes are
application traffic instead, users see multi-second cold starts.

Lifecycle GUCs (`neon.compute_id`, `neon.wal_proposer_id`) that change on
every wake are absorbed into this finding — they are not separate
`config.changed` events to investigate.

## How to verify it yourself

```sql
SELECT current_setting('neon.compute_id', true) AS compute_id,
       extract(epoch FROM now() - pg_postmaster_start_time()) AS uptime_s;
```

Compare `compute_id` and uptime across inspect runs (`context.neon.compute_id`,
`cold_start`).

## How to fix it

Inspect during application traffic, raise the scale-to-zero idle timeout, or
keep a compute warm. `--no-warm` captures the boot sequence on purpose.

## When to ignore it

Dev/preview branches that idle by design.

```toml
[[ignore]]
finding = "compute_replaced"
reason  = "preview branch is meant to scale to zero"
expires = "2027-01-01"
```

## What pgbot cannot see

Why the compute was replaced when the 1:1 observer pattern does not hold
(idle timeout vs resize vs deploy). No Neon API.

## Related

- [high_rollback_ratio](high_rollback_ratio.md) — often probe noise on a just-woken compute.
- [io_timing_off](io_timing_off.md) — another observability finding: missing instrumentation.
