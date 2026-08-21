-- Cluster-wide saturation gauges: current vs configured connections, and the
-- oldest transaction-id age across all databases (transaction-ID wraparound
-- risk). age(datfrozenxid) climbs toward the ~2.1-billion wall past which
-- Postgres refuses writes; a healthy cluster stays well under autovacuum's
-- 200M freeze trigger.
-- max_mxid_age tracks multixact-ID wraparound (mxid_age(datminmxid)); multixacts
-- are consumed by SELECT ... FOR SHARE / FOR UPDATE and FK-check workloads and
-- exhaust toward the same ~2.1B wall as regular transaction ids.
-- conn_used counts what max_connections actually limits: client backends.
-- Background workers, autovacuum, checkpointer/bgwriter/walwriter and PG18's IO
-- workers appear in pg_stat_activity but draw on other limits. pgbot's own pool
-- connections are excluded too (pid <> pg_backend_pid() is rewritten by
-- Target.ExcludeSelf to drop all of them) so the monitor doesn't inflate the very
-- connection-saturation percentage it reports.
--
-- xid age is computed via xid8 subtraction, not age(). age() returns int4 and
-- raises SQLSTATE 22003 on platforms (Neon) whose xid space does not fit in
-- signed 32-bit. pg_current_xact_id() is PG13+ (the oldest version pgbot tests).
SELECT (SELECT count(*) FROM pg_stat_activity
          WHERE backend_type = 'client backend'
            AND pid <> pg_backend_pid())::bigint                   AS conn_used,
       current_setting('max_connections')::bigint                  AS conn_max,
       (SELECT max((pg_current_xact_id() - datfrozenxid::xid8)::bigint) FROM pg_database) AS max_xid_age,
       -- mxid_age returns int4; widen immediately. Mixing datminmxid into xid8
       -- subtraction against pg_current_xact_id() would compare two ID spaces.
       (SELECT max(mxid_age(datminmxid)::bigint) FROM pg_database)                       AS max_mxid_age;
