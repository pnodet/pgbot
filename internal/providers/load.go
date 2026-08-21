package providers

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

//go:embed *.yaml
var files embed.FS

var (
	mu       sync.RWMutex
	byName   map[string]*Profile
	override *Profile
)

func init() {
	loaded, err := loadEmbedded()
	if err != nil {
		panic("providers: " + err.Error())
	}
	byName = loaded
}

func loadEmbedded() (map[string]*Profile, error) {
	entries, err := files.ReadDir(".")
	if err != nil {
		return nil, err
	}
	out := map[string]*Profile{}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".yaml" {
			continue
		}
		b, err := files.ReadFile(e.Name())
		if err != nil {
			return nil, err
		}
		p, err := parseYAML(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		out[strings.ToLower(p.Name)] = p
	}
	return out, nil
}

func parseYAML(b []byte) (*Profile, error) {
	p := Generic()
	if err := yaml.Unmarshal(b, p); err != nil {
		return nil, err
	}
	if p.Name == "" {
		return nil, fmt.Errorf("profile missing name")
	}
	if p.Overrides == nil {
		p.Overrides = map[string]FindingOverride{}
	}
	return p, nil
}

// For returns the profile for a detected provider name. Unknown names get the
// generic self-hosted profile. A --provider-profile override, when set, wins.
func For(name string) *Profile {
	mu.RLock()
	defer mu.RUnlock()
	if override != nil {
		return override
	}
	if p, ok := byName[strings.ToLower(name)]; ok {
		return p
	}
	return Generic()
}

// SetOverride installs a process-wide profile used by For regardless of name.
// Pass nil to clear. Used by --provider-profile and tests.
func SetOverride(p *Profile) {
	mu.Lock()
	defer mu.Unlock()
	override = p
}

// LoadFile reads a user-supplied profile YAML and installs it as the override.
func LoadFile(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	p, err := parseYAML(b)
	if err != nil {
		return fmt.Errorf("provider profile %s: %w", path, err)
	}
	SetOverride(p)
	return nil
}
