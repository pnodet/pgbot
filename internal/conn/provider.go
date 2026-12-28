package conn

import "strings"

// Provider identifies the managed Postgres platform, so pgbot can give a
// provider-specific fix when something needs enabling (notably
// pg_stat_statements, which lands on the degraded path for a large fraction of
// first runs on RDS/Aurora). Detected from the host, version() text, and the
// presence of provider-specific settings — the settings markers make it work
// even when the host is an IP or behind a proxy.
type Provider string

const (
	ProviderRDS      Provider = "rds"
	ProviderAurora   Provider = "aurora"
	ProviderCloudSQL Provider = "cloudsql"
	ProviderAzure    Provider = "azure"
	ProviderSupabase Provider = "supabase"
	ProviderNeon     Provider = "neon"
	ProviderUnknown  Provider = "unknown"
)

// providerMarkers are the best-effort signals gathered during the probe.
type providerMarkers struct {
	Host                 string
	VersionText          string
	HasRDS               bool // a pg_settings row named rds.*
	HasCloudSQL          bool // cloudsql.*
	HasAzure             bool // azure.*
	IsAurora             bool // aurora_version() exists in pg_proc
	HasNeonGUCs          bool // neon.* settings present
	HasNeonExt           bool // pg_extension contains neon
	SyncStandbyNames     string
	HasProhibitOverrides bool // neon.prohibit_superuser_overrides exists
	HasSupabaseExt       bool // pgsodium or supabase_vault
	HasSupabaseSchemas   bool // auth + storage schemas
}

func detectProvider(m providerMarkers) (Provider, float64) {
	h := strings.ToLower(m.Host)
	vt := strings.ToLower(m.VersionText)

	switch {
	case strings.Contains(h, "supabase"):
		if m.HasSupabaseExt || m.HasSupabaseSchemas {
			return ProviderSupabase, 1.0
		}
		return ProviderSupabase, 0.8
	case m.HasNeonGUCs || strings.Contains(h, "neon.tech"):
		return ProviderNeon, neonConfidence(m, h)
	case strings.Contains(h, "postgres.database.azure.com") || m.HasAzure:
		conf := 0.8
		if m.HasAzure && strings.Contains(h, "postgres.database.azure.com") {
			conf = 1.0
		} else if m.HasAzure {
			conf = 1.0
		}
		return ProviderAzure, conf
	case m.IsAurora || strings.Contains(vt, "aurora"):
		conf := 0.8
		if m.IsAurora && m.HasRDS {
			conf = 1.0
		}
		return ProviderAurora, conf
	case strings.Contains(h, "rds.amazonaws.com") || m.HasRDS:
		conf := 0.8
		if strings.Contains(h, "rds.amazonaws.com") && m.HasRDS {
			conf = 1.0
		}
		return ProviderRDS, conf
	case m.HasCloudSQL:
		return ProviderCloudSQL, 1.0
	// Last, and only together: auth/storage are ordinary schema names and
	// pgsodium is a public extension, so neither identifies Supabase alone.
	case m.HasSupabaseExt && m.HasSupabaseSchemas:
		return ProviderSupabase, 0.8
	}
	return ProviderUnknown, 0
}

func neonConfidence(m providerMarkers, host string) float64 {
	confirmations := 0
	if strings.EqualFold(strings.TrimSpace(m.SyncStandbyNames), "walproposer") {
		confirmations++
	}
	if m.HasNeonExt {
		confirmations++
	}
	if m.HasProhibitOverrides {
		confirmations++
	}
	// Primary is neon.* GUCs; host neon.tech is a fallback primary.
	if m.HasNeonGUCs && confirmations > 0 {
		return 1.0
	}
	if m.HasNeonGUCs {
		return 0.8
	}
	if strings.Contains(host, "neon.tech") && confirmations > 0 {
		return 1.0
	}
	return 0.6
}

// PgssInstructions returns the copy-pasteable steps to enable
// pg_stat_statements on this provider.
func (p Provider) PgssInstructions() string {
	switch p {
	case ProviderRDS, ProviderAurora:
		return "add pg_stat_statements to shared_preload_libraries in the DB parameter group and reboot the instance, then: CREATE EXTENSION pg_stat_statements;"
	case ProviderCloudSQL:
		return "set the cloudsql.enable_pg_stat_statements flag on the instance, then: CREATE EXTENSION pg_stat_statements;"
	case ProviderAzure:
		return "add pg_stat_statements to both the azure.extensions and shared_preload_libraries server parameters (a restart applies the latter), then: CREATE EXTENSION pg_stat_statements;"
	case ProviderSupabase, ProviderNeon:
		return "it's preloaded here — just run: CREATE EXTENSION pg_stat_statements;"
	default:
		return "add pg_stat_statements to shared_preload_libraries in postgresql.conf and restart, then: CREATE EXTENSION pg_stat_statements;"
	}
}
