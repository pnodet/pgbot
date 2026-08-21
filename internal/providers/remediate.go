package providers

import (
	"fmt"
	"strings"
)

// QuoteIdent double-quotes a Postgres identifier, escaping embedded quotes.
func QuoteIdent(name string) string {
	if name == "" {
		return "CURRENT_DATABASE()"
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// RemediateGUC picks the highest available settings layer for a GUC change.
func RemediateGUC(layer SettingsLayer, db, name, value string) string {
	switch {
	case layer.AlterSystem:
		return fmt.Sprintf("ALTER SYSTEM SET %s = %s; SELECT pg_reload_conf();", name, value)
	case layer.AlterDBRole:
		return fmt.Sprintf("ALTER DATABASE %s SET %s = %s;", QuoteIdent(db), name, value)
	case layer.ConfFile:
		return fmt.Sprintf("Set %s = %s in postgresql.conf and reload.", name, value)
	default:
		return fmt.Sprintf("Set %s = %s at the highest settings layer your provider allows.", name, value)
	}
}

// RewriteGUCRemediation rewrites a generic "edit postgresql.conf / ALTER SYSTEM /
// reload" remediation when the provider only supports database/role-level GUCs.
func RewriteGUCRemediation(layer SettingsLayer, db, text string) string {
	if text == "" {
		return text
	}
	if layer.ConfFile || layer.AlterSystem || !layer.AlterDBRole {
		return text
	}
	lower := strings.ToLower(text)
	if !strings.Contains(lower, "postgresql.conf") && !strings.Contains(lower, "alter system") && !strings.Contains(lower, "reload") {
		return text
	}
	return text + " On this provider, conf-file edits and ALTER SYSTEM are unavailable; use ALTER DATABASE " + QuoteIdent(db) + " SET … instead."
}
