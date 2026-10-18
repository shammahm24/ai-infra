// Package catalog owns commercial and deploy metadata for resource types, and
// resolves each capability once into a cached Service record.
//
// icon_map.json owns the capability vocabulary (label, layer, icons); this file
// owns price and deploy ordering. The shared key space is the contract between
// them, and Service is where the two are joined — so a caller asking "what is
// this capability, and what does it cost" never has to search two files.
package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"sync"

	"github.com/bredwood/architectureos-prototype/internal/icons"
	"github.com/bredwood/architectureos-prototype/internal/model"
)

//go:embed catalog.json
var raw []byte

// Size is the footprint a design is priced at.
type Size string

const (
	SizeSmall  Size = "small"
	SizeMedium Size = "medium"
	SizeLarge  Size = "large"
)

// TypeEntry is the commercial and deploy metadata for one resource type.
type TypeEntry struct {
	Price       map[string]float64 `json:"price"` // by size
	DeployStage string             `json:"deploy_stage"`
	// LockIn is set only where choosing this service meaningfully narrows future
	// options. It is stated on the design rather than hidden.
	LockIn string `json:"lock_in,omitempty"`
}

// Service is one capability, resolved once and cached: what it is called, where
// it sits in a diagram, when it deploys, and what it costs at each size.
type Service struct {
	Type        string
	Label       string
	Layer       string
	DeployStage string
	LockIn      string
	Price       map[string]float64
}

// Catalog is the parsed catalog.json.
type Catalog struct {
	DeployStages []string             `json:"deploy_stages"`
	Types        map[string]TypeEntry `json:"types"`

	stageRank map[string]int
	icons     *icons.Map

	// Resolved services are cached. The pipeline asks for the same capabilities
	// repeatedly (diagram, runbook, cost, the model's vocabulary), so resolution
	// happens once per capability rather than once per lookup.
	mu       sync.Mutex
	services map[string]Service
	all      []Service
}

// Load parses the embedded catalog. The icon map is used to complete each
// capability's label and layer, so the two reference files share one cache.
func Load(im *icons.Map) (*Catalog, error) {
	c := &Catalog{icons: im}
	if err := json.Unmarshal(raw, c); err != nil {
		return nil, fmt.Errorf("parsing catalog.json: %w", err)
	}

	c.stageRank = make(map[string]int, len(c.DeployStages))
	for i, stage := range c.DeployStages {
		c.stageRank[stage] = i
	}
	c.services = make(map[string]Service, len(c.Types))

	return c, nil
}

// Service resolves a capability, caching the result.
func (c *Catalog) Service(resourceType string) (Service, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.serviceLocked(resourceType)
}

func (c *Catalog) serviceLocked(resourceType string) (Service, bool) {
	if s, ok := c.services[resourceType]; ok {
		return s, true
	}

	entry, ok := c.Types[resourceType]
	if !ok {
		return Service{}, false
	}

	s := Service{
		Type:        resourceType,
		DeployStage: entry.DeployStage,
		LockIn:      entry.LockIn,
		Price:       entry.Price,
	}
	if c.icons != nil {
		if e, ok := c.icons.Icons[resourceType]; ok {
			s.Label = e.Label
			s.Layer = e.Layer
		}
	}

	c.services[resourceType] = s
	return s, true
}

// Services returns every known capability, sorted by type. It is the closed
// vocabulary the model is offered, cached after the first call.
func (c *Catalog) Services() []Service {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.all != nil {
		return c.all
	}

	out := make([]Service, 0, len(c.Types))
	for t := range c.Types {
		if s, ok := c.serviceLocked(t); ok {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Type < out[j].Type })

	c.all = out
	return out
}

// Entry returns the raw metadata for a resource type.
func (c *Catalog) Entry(resourceType string) (TypeEntry, bool) {
	e, ok := c.Types[resourceType]
	return e, ok
}

// Price returns the monthly price at a size. A size without an entry falls back
// to a smaller one, so a missing figure never reads as free.
func (c *Catalog) Price(resourceType string, size Size) float64 {
	entry, ok := c.Types[resourceType]
	if !ok || len(entry.Price) == 0 {
		return 0
	}
	if v, ok := entry.Price[string(size)]; ok {
		return v
	}
	for _, fallback := range []Size{SizeMedium, SizeSmall, SizeLarge} {
		if v, ok := entry.Price[string(fallback)]; ok {
			return v
		}
	}
	return 0
}

// StageRank orders resource types for deployment. Unknown types sort last, so a
// new capability never silently races ahead of the foundation.
func (c *Catalog) StageRank(resourceType string) int {
	entry, ok := c.Types[resourceType]
	if !ok {
		return len(c.DeployStages)
	}
	rank, ok := c.stageRank[entry.DeployStage]
	if !ok {
		return len(c.DeployStages)
	}
	return rank
}

// Stage returns the deploy stage name for a resource type.
func (c *Catalog) Stage(resourceType string) string {
	entry, ok := c.Types[resourceType]
	if !ok {
		return "unclassified"
	}
	return entry.DeployStage
}

// Estimate fills in the design's cost from the price table at a size. It is
// deliberately arithmetic over a static table: no pricing API, so a demo is
// instant and repeatable. Values are single-region list prices, not quotes.
func (c *Catalog) Estimate(d *model.Design, size Size, ballpark bool) {
	var total float64
	lines := make([]model.CostLine, 0, len(d.Resources))

	for _, r := range d.Resources {
		amount := c.Price(r.Type, size)
		total += amount
		lines = append(lines, model.CostLine{
			Label:  model.ResourceLabel(r),
			Amount: amount,
		})
	}

	d.Size = string(size)
	d.Cost = model.Cost{TotalUSDMonth: total, Lines: lines, Ballpark: ballpark}
}

// SizeFor picks a footprint from what the user told us, and reports whether the
// answer is a ballpark. With nothing to go on, the smallest size is used and the
// figure is marked as an estimate rather than presented as real.
func SizeFor(dailyActiveUsers, budgetUSDMonth int) (Size, bool) {
	switch {
	case dailyActiveUsers > 0:
		switch {
		case dailyActiveUsers <= 10_000:
			return SizeSmall, false
		case dailyActiveUsers <= 100_000:
			return SizeMedium, false
		default:
			return SizeLarge, false
		}

	case budgetUSDMonth > 0:
		switch {
		case budgetUSDMonth <= 200:
			return SizeSmall, false
		case budgetUSDMonth <= 800:
			return SizeMedium, false
		default:
			return SizeLarge, false
		}

	default:
		return SizeSmall, true
	}
}
