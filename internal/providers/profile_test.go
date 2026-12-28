package providers

import (
	"testing"

	"github.com/pgrundev/pgbot/internal/model"
)

func TestFor_loadsEmbedded(t *testing.T) {
	p := For("neon")
	if p.Name != "neon" || !p.AssumeSSD {
		t.Fatalf("neon profile: %+v", p)
	}
	if !p.IsProposer("walproposer") {
		t.Error("walproposer should match neon ProposerNames")
	}
	if !p.IsMonitoringApp("compute_ctl") {
		t.Error("compute_ctl should be a monitoring app")
	}
	if !p.IsEphemeralSetting("neon.compute_id") || !p.IsEphemeralSetting("neon.wal_proposer_id") {
		t.Error("neon compute/proposer ids should be ephemeral")
	}
	ov, ok := p.Overrides["fsync_off"]
	if !ok || ov.Verdict != VerdictExpected {
		t.Errorf("fsync_off verdict: %+v", ov)
	}
}

func TestFor_unknownIsGeneric(t *testing.T) {
	p := For("unknown")
	if p.AssumeSSD || !p.SettingsLayer.ConfFile {
		t.Errorf("generic should allow conf-file edits, not assume SSD: %+v", p)
	}
}

func TestApply_expectedVsKeep(t *testing.T) {
	p := For("neon")
	fs := []model.Finding{
		{ID: "fsync_off", Title: "fsync is OFF", Detail: "generic"},
		{ID: "fk_unindexed", Title: "unindexed FK"},
	}
	kept, expected := Apply(p, fs, 1.0, "neondb")
	if len(expected) != 1 || expected[0].ID != "fsync_off" {
		t.Errorf("expected: %+v", expected)
	}
	if len(kept) != 1 || kept[0].ID != "fk_unindexed" {
		t.Errorf("kept: %+v", kept)
	}
}

func TestIsProposer_subset(t *testing.T) {
	p := For("neon")
	if !p.IsProposer("walproposer") || !p.IsProposer("ANY 1 (walproposer)") {
		t.Error("bare and ANY-wrapped walproposer should match")
	}
	if p.IsProposer("ANY 1 (s1,s2)") {
		t.Error("user standbys must not match")
	}
}
