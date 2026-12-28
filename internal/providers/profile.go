package providers

import (
	"fmt"
	"strings"

	"github.com/pgrundev/pgbot/internal/model"
)

type Verdict string

const (
	VerdictKeep     Verdict = "keep"
	VerdictExpected Verdict = "expected"
	VerdictReframe  Verdict = "reframe"
)

// FindingOverride is the per-finding verdict a profile applies after generic
// rules emit. Rule logic never branches on provider name; it consults the
// profile only through this lookup and the structured fields on Profile.
type FindingOverride struct {
	Verdict     Verdict `yaml:"verdict"`
	Severity    string  `yaml:"severity"`
	Explanation string  `yaml:"explanation"`
	Remediation string  `yaml:"remediation"`
	ConsoleHint string  `yaml:"console_hint"`
}

// SettingsLayer is how durable GUC tuning must be applied on this provider.
type SettingsLayer struct {
	ConfFile    bool `yaml:"conf_file"`
	AlterSystem bool `yaml:"alter_system"`
	AlterDBRole bool `yaml:"alter_db_role"`
	Restart     bool `yaml:"restart"`
}

// Profile is one managed-Postgres platform's analysis overlay.
type Profile struct {
	Name              string                     `yaml:"name"`
	AssumeSSD         bool                       `yaml:"assume_ssd"`
	ScaleToZero       bool                       `yaml:"scale_to_zero"`
	SettingsLayer     SettingsLayer              `yaml:"settings_layer"`
	ProposerNames     []string                   `yaml:"proposer_names"`
	MonitoringApps    []string                   `yaml:"monitoring_apps"`
	SuppressSampled   bool                       `yaml:"suppress_sampled"`
	EphemeralSettings []string                   `yaml:"ephemeral_settings"`
	Overrides         map[string]FindingOverride `yaml:"overrides"`
}

// Generic is the self-hosted default: conf-file edits, ALTER SYSTEM, restarts.
func Generic() *Profile {
	return &Profile{
		Name: "unknown",
		SettingsLayer: SettingsLayer{
			ConfFile: true, AlterSystem: true, AlterDBRole: true, Restart: true,
		},
		Overrides: map[string]FindingOverride{},
	}
}

// IsMonitoringApp reports whether application_name is a platform/probe backend
// that must not count as application workload.
func (p *Profile) IsMonitoringApp(name string) bool {
	if p == nil {
		return false
	}
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" || n == "(none)" {
		return false
	}
	for _, a := range p.MonitoringApps {
		if strings.ToLower(a) == n {
			return true
		}
	}
	return false
}

// IsProposer reports whether synchronous_standby_names is this platform's
// WAL proposer (not a user-configured sync standby list).
func (p *Profile) IsProposer(standbyNames string) bool {
	if p == nil || len(p.ProposerNames) == 0 {
		return false
	}
	members := proposerMembers(standbyNames)
	if len(members) == 0 {
		return false
	}
	allowed := map[string]struct{}{}
	for _, n := range p.ProposerNames {
		allowed[strings.ToLower(n)] = struct{}{}
	}
	for _, m := range members {
		if _, ok := allowed[m]; !ok {
			return false
		}
	}
	return true
}

// IsEphemeralSetting reports whether this GUC is a provider lifecycle attribute
// (compute id, proposer id) that churns on every wake — not a config change to
// investigate.
func (p *Profile) IsEphemeralSetting(name string) bool {
	if p == nil {
		return false
	}
	for _, s := range p.EphemeralSettings {
		if strings.EqualFold(s, name) {
			return true
		}
	}
	return false
}

func proposerMembers(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	// Strip ANY N (...) / FIRST N (...) wrappers; a bare name is one member.
	if i := strings.Index(s, "("); i >= 0 {
		if j := strings.LastIndex(s, ")"); j > i {
			s = s[i+1 : j]
		}
	}
	var out []string
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		p = strings.Trim(p, `"`)
		if p != "" {
			out = append(out, strings.ToLower(p))
		}
	}
	return out
}

// Apply splits findings into kept vs provider_expected according to the profile.
// confidence < 1.0 (primary signal without confirmation) reframes expected
// findings with a caveat instead of suppressing them.
func Apply(p *Profile, fs []model.Finding, confidence float64, database string) (kept []model.Finding, expected []model.ExpectedFinding) {
	if p == nil || len(p.Overrides) == 0 {
		return fs, nil
	}
	for _, f := range fs {
		ov, ok := p.Overrides[f.ID]
		if !ok || ov.Verdict == "" || ov.Verdict == VerdictKeep {
			kept = append(kept, rewriteRemediation(p, database, f))
			continue
		}
		switch ov.Verdict {
		case VerdictExpected:
			if confidence > 0 && confidence < 1.0 {
				f.Caveats = append(f.Caveats, fmt.Sprintf(
					"provider detection is unconfirmed (confidence %.1f); this is expected on %s if the detection is right",
					confidence, p.Name))
				if ov.Explanation != "" {
					f.Detail = ov.Explanation
				}
				kept = append(kept, rewriteRemediation(p, database, f))
				continue
			}
			exp := model.ExpectedFinding{
				ID: f.ID, Title: f.Title,
				Explanation: ov.Explanation, ConsoleHint: ov.ConsoleHint,
			}
			if exp.Explanation == "" {
				exp.Explanation = f.Detail
			}
			expected = append(expected, exp)
		case VerdictReframe:
			if ov.Severity != "" {
				f.Severity = ov.Severity
			}
			if ov.Explanation != "" {
				f.Detail = ov.Explanation
			}
			if ov.Remediation != "" {
				f.Remediation = strings.ReplaceAll(ov.Remediation, "{{database}}", QuoteIdent(database))
			} else {
				f = rewriteRemediation(p, database, f)
			}
			if ov.ConsoleHint != "" {
				f.Caveats = append(f.Caveats, ov.ConsoleHint)
			}
			kept = append(kept, f)
		default:
			kept = append(kept, rewriteRemediation(p, database, f))
		}
	}
	return kept, expected
}

func rewriteRemediation(p *Profile, database string, f model.Finding) model.Finding {
	if p == nil {
		return f
	}
	f.Remediation = RewriteGUCRemediation(p.SettingsLayer, database, f.Remediation)
	return f
}
