-- Cluster-wide saturation gauges: current vs configured connections, and the
-- oldest transaction-id age across all databases (transaction-ID wraparound
-- risk). The wraparound wall is ~2.1 billion; a healthy cluster stays well
-- under autovacuum's 200M freeze trigger.
-- max_mxid_age tracks multixact-ID wraparound (datminmxid); multixacts are
-- consumed by SELECT ... FOR SHARE / FOR UPDATE and FK-check workloads.
-- conn_used counts what max_connections actually limits: client backends.
-- Background workers, autovacuum, checkpointer/bgwriter/walwriter and PG18's IO
-- workers appear in pg_stat_activity but draw on other limits. pgbot's own pool
-- connections are excluded too (pid <> pg_backend_pid() is rewritten by
-- Target.ExcludeSelf to drop all of them) so the monitor doesn't inflate the very
-- connection-saturation percentage it reports.
--
-- xid age must not use age() (returns int4, SQLSTATE 22003 past 2^31-1) and
-- must not cast xid::xid8 (not a valid cast on some PG17 builds, SQLSTATE 42846,
-- including Neon). Unsigned 32-bit distance from pg_current_xact_id(), via text,
-- matches age()'s GetTopTransactionId() arithmetic as bigint.
-- mxid_age() has the same int4 overflow; next_multixact_id from
-- pg_control_checkpoint() (pg_monitor) is the current mxid.
SELECT (SELECT count(*) FROM pg_stat_activity
          WHERE backend_type = 'client backend'
            AND pid <> pg_backend_pid())::bigint                   AS conn_used,
       current_setting('max_connections')::bigint                  AS conn_max,
       (SELECT max((((pg_current_xact_id()::text::bigint & 4294967295)
                     - (datfrozenxid::text::bigint & 4294967295)
                     + 4294967296) % 4294967296))
          FROM pg_database)                                        AS max_xid_age,
       (SELECT max((((c.nxt - (d.datminmxid::text::bigint & 4294967295)
                      + 4294967296) % 4294967296)))
          FROM pg_database d
          CROSS JOIN (SELECT ((pg_control_checkpoint()).next_multixact_id::text::bigint
                              & 4294967295) AS nxt) c)             AS max_mxid_age;
