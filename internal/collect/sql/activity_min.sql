-- Fallback when the full activity query overflows (SQLSTATE 22003): counts
-- only, no timestamp extracts. Longest-xact ages stay 0.
SELECT coalesce(state, 'unknown')          AS state,
       coalesce(wait_event_type, '')       AS wait_event_type,
       count(*)::bigint                    AS n,
       0::float8                           AS max_xact_age_s,
       0::float8                           AS max_active_age_s
FROM pg_stat_activity
WHERE pid <> pg_backend_pid()
  AND backend_type = 'client backend'
GROUP BY 1, 2;
