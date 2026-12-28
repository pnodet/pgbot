package findings

import (
	"strings"
	"testing"

	"github.com/pgrundev/pgbot/internal/model"
)

func TestRequiredSyncStandbys(t *testing.T) {
	cases := map[string]int{"": 0, "s1": 1, "s1, s2": 1, "2 (s1,s2,s3)": 2, "ANY 2 (a,b,c)": 2, "FIRST 1 (a, b)": 1, "ANY 3(x,y,z,w)": 3}
	for in, want := range cases {
		if got := requiredSyncStandbys(in); got != want {
			t.Errorf("requiredSyncStandbys(%q)=%d want %d", in, got, want)
		}
	}
}

func TestSyncRepDegraded(t *testing.T) {
	degraded := &model.Context{
		Settings:    &model.Settings{Params: map[string]string{"synchronous_standby_names": "ANY 2 (s1,s2,s3)", "synchronous_commit": "on"}},
		Replication: &model.Replication{Replicas: []model.ReplicaRow{{AppName: "s1", SyncState: "quorum"}, {AppName: "s2", SyncState: "potential"}}},
	}
	if f := has(Compute(degraded), "sync_rep_degraded"); f == nil || f.Severity != model.SeverityCritical {
		t.Fatalf("1 of 2 required sync standbys must be critical, got %+v", f)
	}
	ok := &model.Context{
		Settings:    &model.Settings{Params: map[string]string{"synchronous_standby_names": "ANY 1 (s1,s2)", "synchronous_commit": "on"}},
		Replication: &model.Replication{Replicas: []model.ReplicaRow{{AppName: "s1", SyncState: "quorum"}}},
	}
	if has(Compute(ok), "sync_rep_degraded") != nil {
		t.Error("enough sync standbys must not fire")
	}
	local := &model.Context{Settings: &model.Settings{Params: map[string]string{"synchronous_standby_names": "ANY 2 (s1,s2)", "synchronous_commit": "local"}}}
	if has(Compute(local), "sync_rep_degraded") != nil {
		t.Error("synchronous_commit=local must not fire (sync rep not enforced)")
	}
}

func TestSyncRepDegraded_proposerSlot(t *testing.T) {
	base := func(active bool) *model.Context {
		return &model.Context{
			Server: model.ServerInfo{Provider: "neon", ProviderConfidence: 1.0},
			Settings: &model.Settings{Params: map[string]string{
				"synchronous_standby_names": "walproposer", "synchronous_commit": "on",
			}},
			Replication: &model.Replication{Slots: []model.ReplicationSlot{
				{Name: "wal_proposer_slot", Active: active, WALStatus: "reserved"},
			}},
		}
	}
	if has(Compute(base(true)), "sync_rep_degraded") != nil {
		t.Error("active walproposer slot must satisfy sync_rep on Neon")
	}
	f := has(Compute(base(false)), "sync_rep_degraded")
	if f == nil || f.Severity != model.SeverityCritical {
		t.Fatalf("inactive walproposer slot must fire, got %+v", f)
	}
	if !strings.Contains(f.Detail, "walproposer slot inactive") {
		t.Errorf("Neon detail missing: %s", f.Detail)
	}
	// Generic ANY 1 with zero sync standbys still fires; one present does not.
	none := &model.Context{
		Settings:    &model.Settings{Params: map[string]string{"synchronous_standby_names": "ANY 1 (s1,s2)", "synchronous_commit": "on"}},
		Replication: &model.Replication{},
	}
	if has(Compute(none), "sync_rep_degraded") == nil {
		t.Error("generic cluster with zero sync standbys must fire")
	}
}

func TestReplicaLagTime_gatedOnWAL(t *testing.T) {
	lag, flowing, idle := 120.0, 1000.0, 0.0
	fire := &model.Context{WAL: &model.WAL{BytesPerSec: &flowing}, Replication: &model.Replication{Replicas: []model.ReplicaRow{{AppName: "s1", ReplayLagSec: &lag}}}}
	if has(Compute(fire), "replica_lag_time") == nil {
		t.Error("lag over threshold with WAL flowing should fire")
	}
	stale := &model.Context{WAL: &model.WAL{BytesPerSec: &idle}, Replication: &model.Replication{Replicas: []model.ReplicaRow{{AppName: "s1", ReplayLagSec: &lag}}}}
	if has(Compute(stale), "replica_lag_time") != nil {
		t.Error("no WAL flow must NOT report lag (stale interval)")
	}
}

func TestSyncRepDegraded_proposerSlotUnread(t *testing.T) {
	c := &model.Context{
		Server: model.ServerInfo{Provider: "neon", ProviderConfidence: 1.0},
		Settings: &model.Settings{Params: map[string]string{
			"synchronous_standby_names": "walproposer", "synchronous_commit": "on",
		}},
		Replication: &model.Replication{}, // the slot query failed or was denied
	}
	if f := has(Compute(c), "sync_rep_degraded"); f != nil {
		t.Errorf("an unread slot list is not an outage, got %+v", f)
	}
}
