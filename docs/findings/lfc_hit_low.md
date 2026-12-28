---
id: lfc_hit_low
severity: warn
critical_when: ""
dimension: latency
object: cluster
scope: workload
requires: [neon]
thresholds: []
related: [low_cache_hit]
---

# lfc_hit_low

**Severity:** warn · **Dimension:** latency · **Object identity:** `cluster` (see [configuration](../configuration.md)) · **Requires:** Neon

## What pgbot observed

Neon's Local File Cache hit ratio (from the `neon` extension's
`neon_stat_file_cache` view, not `shared_buffers`) is below 90%. This is a different cache from Postgres's buffer
pool.

## Why it matters

A miss in LFC becomes a getpage to the pageserver. That is the latency path on
Neon. Raising `shared_buffers` does not fix it; more compute RAM (larger LFC) or
a smaller working set does.

## How to verify it yourself

```sql
SELECT * FROM neon_stat_file_cache;  -- schema-qualify if neon is not on your search_path
```

## How to fix it

Increase compute size so more of the working set fits in LFC, or reduce the
working set (indexes, less seq-scan). Do not raise `shared_buffers` as the
primary lever.

## When to ignore it

A brief miss storm after a scale-up or a cold cache after suspend. Re-check under
application traffic (`pgbot inspect`; auto-waits after a scale-to-zero wake).

```toml
[[ignore]]
finding = "lfc_hit_low"
reason  = "expected after compute resize; re-check next week"
expires = "2027-01-01"
```

## What pgbot cannot see

Anything when the `neon` extension is not installed in the connected database: the
view does not exist there, and pgbot reports no ratio. The counters are cumulative
since the compute started. pgbot does not call the Neon HTTP API.

## Related

- [low_cache_hit](low_cache_hit.md) — `shared_buffers` hit ratio, a different signal.
