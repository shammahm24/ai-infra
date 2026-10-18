// Package icons resolves a resource type and provider to display information.
//
// It exists because the three official icon sets are organised differently: AWS
// uses clean per-service names under a category, Azure prefixes numeric ids, and
// GCP currently ships category-level icons only. The map normalises all of that
// behind one key.
package icons

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/bredwood/architectureos-prototype/assets"
)

// ProviderEntry is the per-provider half of an icon map entry.
type ProviderEntry struct {
	Icon            *string `json:"icon"`
	Name            *string `json:"name"`
	ProvisionalIcon bool    `json:"provisionalIcon"`
}

// Entry is one canonical capability.
type Entry struct {
	Label     string                   `json:"label"`
	Layer     string                   `json:"layer"`
	Providers map[string]ProviderEntry `json:"providers"`
}

// Map is the parsed icon_map.json.
type Map struct {
	Version   int              `json:"version"`
	Base      string           `json:"base"`
	Providers []string         `json:"providers"`
	Layers    []string         `json:"layers"`
	Icons     map[string]Entry `json:"icons"`
}

// Resolved is everything the renderer needs for one node.
type Resolved struct {
	Type         string
	Provider     string
	Label        string // generic capability, shown as the primary name
	ProviderName string // provider service name, shown as subtext
	Layer        string
	IconURL      string // empty when there is no icon: render a labelled box
	Provisional  bool
}

// Load parses the embedded map once.
func Load() (*Map, error) {
	m := &Map{}
	if err := json.Unmarshal(assets.IconMapJSON, m); err != nil {
		return nil, fmt.Errorf("parsing icon_map.json: %w", err)
	}
	if m.Base == "" {
		m.Base = "icons"
	}
	return m, nil
}

// Resolve returns display information for a resource type on a given provider.
// An unknown type or provider yields an error so it surfaces at build time
// rather than rendering an empty node.
func (m *Map) Resolve(resourceType, provider string) (Resolved, error) {
	entry, ok := m.Icons[resourceType]
	if !ok {
		return Resolved{}, fmt.Errorf("icon_map.json has no entry for resource type %q", resourceType)
	}

	p, ok := entry.Providers[provider]
	if !ok {
		return Resolved{}, fmt.Errorf("resource type %q has no entry for provider %q", resourceType, provider)
	}

	r := Resolved{
		Type:        resourceType,
		Provider:    provider,
		Label:       entry.Label,
		Layer:       entry.Layer,
		Provisional: p.ProvisionalIcon,
	}
	if p.Name != nil {
		r.ProviderName = *p.Name
	}
	// A nil icon is meaningful: the node renders as a labelled box rather than
	// borrowing another service's icon.
	if p.Icon != nil {
		r.IconURL = m.URL(*p.Icon)
	}
	return r, nil
}

// URL builds the servable path for an icon. Segments are escaped because the GCP
// set contains directory names with spaces.
func (m *Map) URL(iconPath string) string {
	segments := strings.Split(iconPath, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return "/" + m.Base + "/" + strings.Join(segments, "/")
}

// Validate reports map entries whose icon file is missing from the embedded set,
// and entries whose provider list does not cover every declared provider. It is
// intended to run at startup: a typo in a path would otherwise be an invisible
// broken image in a demo.
func (m *Map) Validate() []string {
	var problems []string

	for typ, entry := range m.Icons {
		for _, provider := range m.Providers {
			p, ok := entry.Providers[provider]
			if !ok {
				problems = append(problems, fmt.Sprintf("%s: no entry for provider %s", typ, provider))
				continue
			}
			if p.Icon == nil {
				continue
			}
			fsPath := m.Base + "/" + *p.Icon
			if _, err := assets.IconsFS.Open(fsPath); err != nil {
				problems = append(problems, fmt.Sprintf("%s [%s]: icon not embedded: %s", typ, provider, fsPath))
			}
		}
	}

	return problems
}

// LayerOrder returns the declared layer sequence, used for diagram columns.
func (m *Map) LayerOrder() []string {
	if len(m.Layers) > 0 {
		return m.Layers
	}
	return []string{"external", "edge", "compute", "messaging", "data", "platform"}
}
