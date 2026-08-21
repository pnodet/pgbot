---
id: settings_not_durable
severity: info
critical_when: ""
dimension: risk
object: setting
scope: infra
requires: []
thresholds: []
related: [statement_timeout_unset, random_page_cost_high, io_timing_off]
---

# settings_not_durable

**Severity:** info · **Dimension:** risk · **Object identity:** `setting:<guc>` (see [configuration](../configuration.md)) · **Requires:** an AlterDBRole-only provider (Neon)

## What pgbot observed

On a provider whose only durable GUC layer is `ALTER DATABASE` / `ALTER ROLE`, one
or more tuning parameters in the whitelist have `pg_settings.source` of `session`
or `client`. Those values will not survive a compute swap.

## Why it matters

Neon (and similar) replace the compute on suspend/scale. A `SET` in the current
session, or a client-startup option, is gone on the next wake. Tuning you thought
was applied (`statement_timeout`, `random_page_cost`, `track_io_timing`) silently
reverts.

## How to verify it yourself

```sql
SELECT name, setting, source
FROM pg_settings
WHERE name IN ('statement_timeout', 'random_page_cost', 'track_io_timing')
  AND source IN ('session', 'client');
```

## How to fix it

```sql
ALTER DATABASE current_database() SET statement_timeout = '60s';
```

Reconnect (or start a new session) so the database-level setting takes effect.

## When to ignore it

A session SET is intentional for this connection only (a one-off batch job).

```toml
[[ignore]]
finding = "settings_not_durable"
object  = "setting:statement_timeout"
reason  = "session SET is intentional for this inspect role"
expires = "2027-01-01"
```

## What pgbot cannot see

pgbot cannot see Neon console project settings. It only reads `pg_settings.source`.

## Related

- [statement_timeout_unset](statement_timeout_unset.md)
- [random_page_cost_high](random_page_cost_high.md)
- [io_timing_off](io_timing_off.md)
