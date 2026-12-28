---
id: cluster_size_high
severity: warn
critical_when: at 95% of neon.max_cluster_size
dimension: storage
object: cluster
scope: infra
requires: [neon]
thresholds: []
related: []
---

# cluster_size_high

**Severity:** warn (critical at 95% of the limit) · **Dimension:** storage · **Object identity:** `cluster` (see [configuration](../configuration.md)) · **Requires:** Neon

## What pgbot observed

The databases on this compute add up to at least 80% of `neon.max_cluster_size`
(a setting in MB; `-1` means no limit). Critical at 95%.

## Why it matters

Writes start failing when the project hits the storage limit. This is
branch/project size, not compute RAM.

## How to verify it yourself

```sql
SELECT pg_size_pretty(sum(pg_database_size(oid))) AS total_size,
       current_setting('neon.max_cluster_size', true) AS max_cluster_size
FROM pg_database;
```

## How to fix it

Drop unused branches, `VACUUM (FULL)` or truncate bloat, or raise the project's
size limit in the Neon console.

## When to ignore it

A branch that is supposed to be near the plan cap, with console quota already
raised.

```toml
[[ignore]]
finding = "cluster_size_high"
reason  = "quota increase is pending in the Neon console"
expires = "2027-01-01"
```

## What pgbot cannot see

Other branches in the same Neon project. Databases the role can neither connect to
nor size through `pg_read_all_stats` are left out of the total.

## Related

None.
