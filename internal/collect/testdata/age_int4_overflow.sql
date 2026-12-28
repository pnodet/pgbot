-- Regression fixture: the pre-fix horizon/limits xid-age expressions.
-- age() and mxid_age() return int4. On Neon (and any platform whose xid
-- arithmetic does not fit in signed 32-bit) they raise:
--   ERROR: integer out of range (SQLSTATE 22003)
-- which marked the activity/limits/horizon sections unavailable.
--
-- Do not run this against Neon. The live collector SQL uses unsigned 32-bit
-- xid distance via text ((pg_current_xact_id()::text::bigint & 2^32-1) - …).
-- age() raises 22003; xid::xid8 raises 42846 on some PG17 builds.
-- TestSQL_noInt4Casts and TestSQL_xid8AgeHelper guard the live files.
SELECT max(age(datfrozenxid)) FROM pg_database;
SELECT max(mxid_age(datminmxid)) FROM pg_database;
SELECT age(backend_xmin) FROM pg_stat_activity WHERE backend_xmin IS NOT NULL;
