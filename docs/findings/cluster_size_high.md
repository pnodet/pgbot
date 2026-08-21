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

`pg_database_size(current_database())` is at least 80% of `neon.max_cluster_size`.
pgbot treats `neon.max_cluster_size` as **8 KiB pages** (16777216 → 128 GiB).
Critical at 95%.

## Why it matters

Writes start failing when the project hits the storage limit. This is
branch/project size, not compute RAM.

## How to verify it yourself

```sql
SELECT pg_size_pretty(pg_database_size(current_database())) AS db_size,
       current_setting('neon.max_cluster_size') AS max_cluster_pages;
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

Other branches in the same Neon project — it sizes the connected database only.
The 8 KiB page assumption is documented next to the conversion.

## Related

None.
