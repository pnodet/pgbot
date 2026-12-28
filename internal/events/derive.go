// Package events derives what CHANGED in a database's schema, configuration and
// lifecycle between two runs — the timeline a future correlation engine needs.
// Deltas say a number moved; events say something happened.
package events

import (
	"regexp"
	"strings"
	"time"

	"github.com/pgrundev/pgbot/internal/model"
	"github.com/pgrundev/pgbot/internal/providers"
)

// inferredConfidence is used for schema changes we only know happened somewhere
// in the (prevAt, curAt) window. Real-timestamp events (reset/restart) get 1.0.
const inferredConfidence = 0.5

// redactSetting matches setting names whose VALUES must never be stored.
var redactSetting = regexp.MustCompile(`(?i)(password|_key$|^ssl_.*_file$)`)

// Derive compares the current run against the previous one and returns the
// events between them. prevSchema is the previous schema fingerprint (loaded
// from the store; the Context's Schema is not serialized). prevAt is when the
// previous run was taken; cur.CollectedAt is now.
func Derive(cur *model.Context, prevSchema []model.SchemaObject, prevSettings map[string]string, prevAt time.Time) []model.Event {
	var out []model.Event
	window := func(e model.Event) model.Event {
		a, b := prevAt, cur.CollectedAt
		e.OccurredAfter, e.OccurredBefore = &a, &b
		e.Confidence = inferredConfidence
		return e
	}

	// Lifecycle events carry REAL timestamps (confidence 1.0).
	if cur.Window.StatsResetAt != nil && after(cur.Window.StatsResetAt, prevAt) {
		out = append(out, model.Event{Kind: "stats.reset", Object: cur.Server.Database,
			OccurredAfter: cur.Window.StatsResetAt, OccurredBefore: cur.Window.StatsResetAt, Confidence: 1.0})
	}
	if cur.Window.PostmasterStartAt != nil && after(cur.Window.PostmasterStartAt, prevAt) {
		out = append(out, model.Event{Kind: "server.restarted", Object: cur.Server.Database,
			OccurredAfter: cur.Window.PostmasterStartAt, OccurredBefore: cur.Window.PostmasterStartAt, Confidence: 1.0})
	}

	// Schema diff (inferred window).
	if cur.Schema != nil {
		out = append(out, schemaEvents(prevSchema, cur.Schema.Objects, window)...)
	}

	// Config diff (inferred window). Provider-lifecycle GUCs (compute id) are
	// not config.changed — they fold into server.restarted, or a dedicated
	// provider.compute_recycled when the postmaster timestamp did not move.
	restarted := cur.Window.PostmasterStartAt != nil && after(cur.Window.PostmasterStartAt, prevAt)
	out = append(out, configEvents(prevSettings, currentSettings(cur), window, providers.For(cur.Server.Provider), restarted)...)

	return out
}

func schemaEvents(prev, cur []model.SchemaObject, window func(model.Event) model.Event) []model.Event {
	if len(prev) == 0 {
		return nil // no prior fingerprint — nothing to compare, first observation
	}
	prevByID := index(prev)
	curByID := index(cur)
	var out []model.Event

	for id, o := range curByID {
		p, existed := prevByID[id]
		if !existed {
			out = append(out, window(model.Event{Kind: created(o.Kind), Object: o.Identity, After: o.Definition}))
			continue
		}
		if p.DefinitionHash != o.DefinitionHash {
			out = append(out, window(model.Event{Kind: changed(o.Kind), Object: o.Identity, Before: p.Definition, After: o.Definition}))
		}
	}
	for id, p := range prevByID {
		if _, ok := curByID[id]; !ok {
			out = append(out, window(model.Event{Kind: dropped(p.Kind), Object: p.Identity, Before: p.Definition}))
		}
	}
	return out
}

func configEvents(prev, cur map[string]string, window func(model.Event) model.Event, profile *providers.Profile, restarted bool) []model.Event {
	if len(prev) == 0 {
		return nil
	}
	var out []model.Event
	seen := map[string]bool{}
	recycled := false
	for name, v := range cur {
		seen[name] = true
		if isEphemeralName(profile, name) {
			if pv, ok := prev[name]; !ok || pv != v {
				recycled = true
			}
			continue
		}
		if pv, ok := prev[name]; ok && pv != v {
			out = append(out, window(model.Event{Kind: "config.changed", Object: name,
				Before: redact(name, pv), After: redact(name, v)}))
		} else if !ok {
			out = append(out, window(model.Event{Kind: "config.changed", Object: name, After: redact(name, v)}))
		}
	}
	for name, pv := range prev {
		if seen[name] {
			continue
		}
		if isEphemeralName(profile, name) {
			recycled = true
			continue
		}
		out = append(out, window(model.Event{Kind: "config.changed", Object: name, Before: redact(name, pv)}))
	}
	if recycled && !restarted {
		out = append(out, window(model.Event{Kind: "provider.compute_recycled", Object: profileName(profile)}))
	}
	return out
}

func profileName(p *providers.Profile) string {
	if p == nil || p.Name == "" {
		return "compute"
	}
	return p.Name
}

// isEphemeralName reports provider-lifecycle GUCs. The profile list is the
// source of truth; neon.compute_id / neon.wal_proposer_id are always ephemeral
// even if detection failed and the generic profile is in use.
func isEphemeralName(profile *providers.Profile, name string) bool {
	if profile != nil && profile.IsEphemeralSetting(name) {
		return true
	}
	switch strings.ToLower(name) {
	case "neon.compute_id", "neon.wal_proposer_id":
		return true
	}
	return false
}

// AbsorbComputeChurn drops lifecycle GUC noise that the compute_replaced finding
// already synthesizes. Ephemeral config.changed events are always removed;
// provider.compute_recycled is removed only while that finding is active.
func AbsorbComputeChurn(evs []model.Event, computeReplaced bool) []model.Event {
	if len(evs) == 0 {
		return evs
	}
	out := make([]model.Event, 0, len(evs))
	for _, e := range evs {
		if e.Kind == "config.changed" && isEphemeralName(nil, e.Object) {
			continue
		}
		if computeReplaced && e.Kind == "provider.compute_recycled" {
			continue
		}
		out = append(out, e)
	}
	return out
}

func currentSettings(c *model.Context) map[string]string {
	if c.Settings == nil {
		return nil
	}
	return c.Settings.Overrides
}

func redact(name, val string) string {
	if redactSetting.MatchString(name) {
		return "«redacted»"
	}
	return val
}

func index(objs []model.SchemaObject) map[string]model.SchemaObject {
	m := make(map[string]model.SchemaObject, len(objs))
	for _, o := range objs {
		m[o.Kind+":"+o.Identity] = o
	}
	return m
}

func after(t *time.Time, ref time.Time) bool { return t != nil && t.After(ref) }

// created/dropped/changed map an object kind to its event kind.
func created(kind string) string { return "schema." + objectNoun(kind) + "_created" }
func dropped(kind string) string { return "schema." + objectNoun(kind) + "_dropped" }
func changed(kind string) string {
	switch kind {
	case "column":
		return "schema.column_type_changed"
	case "extension":
		return "schema.extension_changed"
	case "constraint":
		return "schema.constraint_changed"
	default:
		return "schema." + objectNoun(kind) + "_changed"
	}
}

func objectNoun(kind string) string {
	// created/dropped nouns: index/table/column/constraint/extension/sequence
	if kind == "" {
		return "object"
	}
	return strings.ToLower(kind)
}
