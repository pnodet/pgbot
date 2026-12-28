package conn

import (
	"strings"
	"testing"
)

func TestDetectProvider(t *testing.T) {
	cases := []struct {
		name string
		m    providerMarkers
		want Provider
	}{
		{"supabase host", providerMarkers{Host: "db.abc.supabase.co"}, ProviderSupabase},
		{"neon host", providerMarkers{Host: "ep-x.neon.tech"}, ProviderNeon},
		{"azure host", providerMarkers{Host: "srv.postgres.database.azure.com"}, ProviderAzure},
		{"azure by setting", providerMarkers{Host: "10.0.0.5", HasAzure: true}, ProviderAzure},
		{"aurora by fn", providerMarkers{Host: "x.rds.amazonaws.com", IsAurora: true}, ProviderAurora},
		{"rds host", providerMarkers{Host: "x.rds.amazonaws.com", HasRDS: true}, ProviderRDS},
		{"cloudsql by setting", providerMarkers{Host: "127.0.0.1", HasCloudSQL: true}, ProviderCloudSQL},
		{"self-hosted", providerMarkers{Host: "127.0.0.1"}, ProviderUnknown},
		{"neon by GUC + walproposer", providerMarkers{HasNeonGUCs: true, SyncStandbyNames: "walproposer"}, ProviderNeon},
		{"neon with auth+storage schemas", providerMarkers{HasNeonGUCs: true, HasSupabaseSchemas: true, HasSupabaseExt: true}, ProviderNeon},
		{"auth+storage schemas alone", providerMarkers{Host: "127.0.0.1", HasSupabaseSchemas: true}, ProviderUnknown},
		{"pgsodium alone", providerMarkers{Host: "127.0.0.1", HasSupabaseExt: true}, ProviderUnknown},
		{"supabase behind an IP", providerMarkers{Host: "10.0.0.5", HasSupabaseExt: true, HasSupabaseSchemas: true}, ProviderSupabase},
		{"neon host only", providerMarkers{Host: "ep-x.neon.tech"}, ProviderNeon},
	}
	for _, c := range cases {
		if got, conf := detectProvider(c.m); got != c.want {
			t.Errorf("%s: detectProvider = %q, want %q", c.name, got, c.want)
		} else if c.want != ProviderUnknown && conf < 0.5 {
			t.Errorf("%s: confidence %.2f too low for a positive detection", c.name, conf)
		}
	}
}

func TestNeonConfidence(t *testing.T) {
	_, conf := detectProvider(providerMarkers{Host: "ep-x.neon.tech"})
	if conf >= 1.0 {
		t.Errorf("host-only neon should be unconfirmed, got %.2f", conf)
	}
	_, conf = detectProvider(providerMarkers{HasNeonGUCs: true, SyncStandbyNames: "walproposer", HasNeonExt: true})
	if conf != 1.0 {
		t.Errorf("GUC + confirmation should be 1.0, got %.2f", conf)
	}
	_, conf = detectProvider(providerMarkers{HasNeonGUCs: true})
	if conf >= 1.0 {
		t.Errorf("GUC without confirmation should be <1.0, got %.2f", conf)
	}
}

func TestPgssInstructions(t *testing.T) {
	cases := map[Provider]string{
		ProviderRDS:      "parameter group",
		ProviderAurora:   "reboot",
		ProviderCloudSQL: "cloudsql.enable_pg_stat_statements",
		ProviderAzure:    "azure.extensions",
		ProviderSupabase: "preloaded",
		ProviderNeon:     "preloaded",
		ProviderUnknown:  "shared_preload_libraries",
	}
	for p, want := range cases {
		if got := p.PgssInstructions(); !strings.Contains(got, want) {
			t.Errorf("%s instructions missing %q: %q", p, want, got)
		}
		if !strings.Contains(p.PgssInstructions(), "CREATE EXTENSION pg_stat_statements") {
			t.Errorf("%s instructions should always include the CREATE EXTENSION step", p)
		}
	}
}
