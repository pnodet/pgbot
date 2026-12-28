package findings

import (
	"strings"
	"testing"

	"github.com/pgrundev/pgbot/internal/model"
)

func neonStock() *model.Context {
	return &model.Context{
		Server: model.ServerInfo{Provider: "neon", ProviderConfidence: 1.0, Database: "neondb"},
		Settings: &model.Settings{Params: map[string]string{
			"fsync":                     "off",
			"full_page_writes":          "off",
			"ignore_checksum_failure":   "on",
			"data_checksums":            "off",
			"random_page_cost":          "4",
			"statement_timeout":         "0",
			"track_io_timing":           "off",
			"synchronous_standby_names": "walproposer",
			"synchronous_commit":        "on",
		}},
		Indexes: &model.Indexes{
			UnindexedFKs: []model.UnindexedFK{
				{Schema: "public", Table: "line_items", Constraint: "fk_order", Columns: "order_id", ChildBytes: 2 << 30},
			},
			Redundant: []model.RedundantIndex{
				{Schema: "public", Table: "t", Name: "idx_x", CoveredBy: "idx_x_y", Bytes: 100 << 20},
			},
		},
		Replication: &model.Replication{
			Slots: []model.ReplicationSlot{{Name: "wal_proposer_slot", Active: true, WALStatus: "reserved"}},
		},
	}
}

func hasExpected(c *model.Context, id string) bool {
	for _, e := range c.ProviderExpected {
		if e.ID == id {
			return true
		}
	}
	return false
}

func TestNeonProfile_suppressesFalseCriticals(t *testing.T) {
	c := neonStock()
	fs := Compute(c)

	for _, id := range []string{"fsync_off", "full_page_writes_off", "ignore_checksum_failure_on", "checksums_disabled"} {
		if has(fs, id) != nil {
			t.Errorf("%s must be moved to provider_expected, still in findings", id)
		}
		if !hasExpected(c, id) {
			t.Errorf("provider_expected missing %s", id)
		}
	}
	if len(c.ProviderExpected) != 4 {
		t.Errorf("provider_expected len=%d want 4: %+v", len(c.ProviderExpected), c.ProviderExpected)
	}
	for _, f := range fs {
		if f.Severity == model.SeverityCritical {
			t.Errorf("stock Neon must have zero criticals, got %s (%s)", f.ID, f.Title)
		}
	}
	if has(fs, "fk_unindexed") == nil {
		t.Error("fk_unindexed must still fire")
	}
	if has(fs, "redundant_indexes") == nil {
		t.Error("redundant_indexes must still fire")
	}
	rpc := has(fs, "random_page_cost_high")
	if rpc == nil {
		t.Fatal("random_page_cost_high must still fire (reframed)")
	}
	if !strings.Contains(rpc.Remediation, "ALTER DATABASE") {
		t.Errorf("neon rpc remediation must be ALTER DATABASE, got %q", rpc.Remediation)
	}
	if strings.Contains(strings.ToLower(rpc.Remediation), "postgresql.conf") || strings.Contains(strings.ToLower(rpc.Remediation), "reload") {
		t.Errorf("neon rpc remediation must not mention conf files or reload: %q", rpc.Remediation)
	}
}

func TestNeonProfile_genericStillFiresCriticals(t *testing.T) {
	c := neonStock()
	c.Server.Provider = "unknown"
	c.Server.ProviderConfidence = 0
	fs := Compute(c)
	for _, id := range []string{"fsync_off", "full_page_writes_off", "ignore_checksum_failure_on"} {
		f := has(fs, id)
		if f == nil || f.Severity != model.SeverityCritical {
			t.Errorf("%s must be critical on generic, got %+v", id, f)
		}
	}
	if len(c.ProviderExpected) != 0 {
		t.Errorf("generic must not populate provider_expected, got %v", c.ProviderExpected)
	}
}

func TestNeonProfile_unconfirmedDoesNotSuppress(t *testing.T) {
	c := neonStock()
	c.Server.ProviderConfidence = 0.6
	fs := Compute(c)
	f := has(fs, "fsync_off")
	if f == nil {
		t.Fatal("unconfirmed neon must keep fsync_off in findings")
	}
	if len(f.Caveats) == 0 {
		t.Error("unconfirmed neon must caveat rather than suppress")
	}
	if hasExpected(c, "fsync_off") {
		t.Error("unconfirmed neon must not fully suppress into provider_expected")
	}
}

func TestComputeReplaced_observerWake(t *testing.T) {
	c := &model.Context{
		Server: model.ServerInfo{Provider: "neon"},
		Neon: &model.NeonStatus{
			ComputeID:         "c3",
			PriorComputeIDs:   []string{"c1", "c2"},
			HistorySnapshots:  3,
			HistoryColdStarts: 3,
		},
	}
	f := has(Compute(c), "compute_replaced")
	if f == nil {
		t.Fatal("expected compute_replaced")
	}
	if f.Impact.Dimension != model.DimObservability {
		t.Errorf("dimension=%q, want observability", f.Impact.Dimension)
	}
	if !strings.Contains(f.Title, "pgbot woke") {
		t.Errorf("observer pattern must name pgbot as the wake, got %q", f.Title)
	}
	if !strings.Contains(f.Detail, "never capture application traffic") {
		t.Errorf("detail should say the window cannot capture the app, got %q", f.Detail)
	}
}

func TestComputeReplaced_genericChurn(t *testing.T) {
	c := &model.Context{
		Server: model.ServerInfo{Provider: "neon"},
		Neon: &model.NeonStatus{
			ComputeID:         "c3",
			PriorComputeIDs:   []string{"c1", "c2"},
			HistorySnapshots:  8,
			HistoryColdStarts: 3,
		},
	}
	f := has(Compute(c), "compute_replaced")
	if f == nil {
		t.Fatal("expected compute_replaced")
	}
	if strings.Contains(f.Title, "pgbot woke") {
		t.Errorf("mixed history must not claim observer-only, got %q", f.Title)
	}
	if f.Impact.Dimension != model.DimObservability {
		t.Errorf("dimension=%q", f.Impact.Dimension)
	}
}
