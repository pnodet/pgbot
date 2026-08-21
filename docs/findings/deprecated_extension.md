---
id: deprecated_extension
severity: info
critical_when: ""
dimension: risk
object: cluster
scope: schema
requires: [neon]
thresholds: []
related: []
---

# deprecated_extension

**Severity:** info · **Dimension:** risk · **Object identity:** `cluster` (see [configuration](../configuration.md)) · **Requires:** Neon

## What pgbot observed

The intersection of `neon.deprecated_extensions` and installed `pg_extension`
names is non-empty.

## Why it matters

Neon retires extensions from the image. A deprecated extension will eventually
fail to load on a new compute.

## How to verify it yourself

```sql
SELECT e.extname
FROM pg_extension e
WHERE e.extname = ANY (string_to_array(current_setting('neon.deprecated_extensions', true), ','));
```

## How to fix it

Follow Neon's migration notes for each listed extension, then `DROP EXTENSION`
once unused.

## When to ignore it

A known leftover you are already migrating.

```toml
[[ignore]]
finding = "deprecated_extension"
reason  = "migration scheduled; extension still required this quarter"
expires = "2027-01-01"
```

## What pgbot cannot see

The replacement extension or the removal timeline — only the GUC ∩ catalog.

## Related

None.
