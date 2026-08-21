-- Unlimited client-backend counts by application_name. Activity.Connections is
-- LIMIT 10 (top contributors); the rollback workload gate needs the full set so
-- a platform-only window (pgbot + compute_ctl) isn't mistaken for application
-- traffic.
SELECT coalesce(nullif(application_name, ''), '(none)') AS app_name,
       count(*)::bigint                                 AS n
FROM pg_stat_activity
WHERE backend_type = 'client backend' AND pid <> pg_backend_pid()
GROUP BY 1;
