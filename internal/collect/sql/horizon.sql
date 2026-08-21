-- What pins the vacuum/xmin horizon: dead tuples cannot be reclaimed past the
-- oldest xmin held by (1) a long-open transaction, (2) a replica's
-- hot_standby_feedback (arrives as backend_xmin on the primary), (3) a
-- replication slot's xmin / catalog_xmin, or (4) a prepared (2PC) transaction
-- (invisible in pg_stat_activity). One row per candidate holder, with the age of
-- its xmin in transactions and, where a timestamp exists, its wall-clock age in
-- seconds. NO query text (PII) — the holder is named by pid/slot/gid/client only.
--
-- xmin age uses xid8 subtraction, not age(). age() returns int4 and raises
-- SQLSTATE 22003 on platforms (Neon) whose xid space does not fit in signed
-- 32-bit. See testdata/age_int4_overflow.sql for the pre-fix expression.
SELECT source, holder, xmin_age::bigint AS xmin_age, age_s::float8 AS age_s, detail
FROM (
  SELECT 'backend'            AS source,
         pid::text            AS holder,
         (pg_current_xact_id() - backend_xmin::xid8)::bigint AS xmin_age,
         coalesce(extract(epoch FROM now() - xact_start), 0)::float8 AS age_s,
         btrim(coalesce(state, '') ||
           CASE WHEN xact_start IS NOT NULL
                THEN ', xact ' || round(extract(epoch FROM now() - xact_start))::text || 's'
                ELSE '' END, ', ') AS detail
  FROM pg_stat_activity
  WHERE backend_xmin IS NOT NULL AND pid <> pg_backend_pid()

  UNION ALL
  SELECT 'replication_slot', slot_name,
         greatest(
           coalesce((pg_current_xact_id() - xmin::xid8)::bigint, 0),
           coalesce((pg_current_xact_id() - catalog_xmin::xid8)::bigint, 0)
         ),
         0::float8,
         CASE WHEN active THEN 'active' ELSE 'inactive' END
  FROM pg_replication_slots
  WHERE xmin IS NOT NULL OR catalog_xmin IS NOT NULL

  UNION ALL
  SELECT 'standby_feedback',
         coalesce(host(client_addr), application_name, 'standby'),
         (pg_current_xact_id() - backend_xmin::xid8)::bigint,
         0::float8,
         'hot_standby_feedback'
  FROM pg_stat_replication
  WHERE backend_xmin IS NOT NULL

  UNION ALL
  SELECT 'prepared_xact', gid, (pg_current_xact_id() - "transaction"::xid8)::bigint,
         coalesce(extract(epoch FROM now() - prepared), 0)::float8,
         'prepared ' || round(extract(epoch FROM now() - prepared))::text || 's ago'
  FROM pg_prepared_xacts
) h
WHERE xmin_age IS NOT NULL AND xmin_age > 0
ORDER BY xmin_age DESC
LIMIT 10;
