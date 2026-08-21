---
id: compute_replaced
severity: info
critical_when: ""
dimension: throughput
object: cluster
scope: history
requires: [neon]
thresholds: []
related: [high_rollback_ratio]
---

# compute_replaced

**Severity:** info · **Dimension:** throughput · **Object identity:** `cluster` (see [configuration](../configuration.md)) · **Requires:** Neon, a baseline store

## What pgbot observed

`neon.compute_id` took at least three distinct values across recent stored
snapshots. The compute is being suspended or replaced often.

## Why it matters

Each replacement is a cold start. Sampled rates from a just-woken compute
describe pgbot connecting, not the application. Frequent churn also means
session GUCs and in-memory state do not persist.

## How to verify it yourself

```sql
SELECT current_setting('neon.compute_id', true) AS compute_id;
```

Compare the value across inspect runs (it is stored on `context.neon.compute_id`).

## How to fix it

Align pgbot's schedule with application traffic, or pass `--warm` so the sample
window starts after the compute is up. Consider a scale-to-zero floor that
keeps a replica warm if the workload is latency-sensitive.

## When to ignore it

Dev/preview branches that idle by design.

```toml
[[ignore]]
finding = "compute_replaced"
reason  = "preview branch is meant to scale to zero"
expires = "2027-01-01"
```

## What pgbot cannot see

Why the compute was replaced (idle timeout vs resize vs deploy). No Neon API.

## Related

- [high_rollback_ratio](high_rollback_ratio.md) — often probe noise on a just-woken compute.
