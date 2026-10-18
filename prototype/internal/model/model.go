// Package model holds the vocabulary shared by every stage of the pipeline.
//
// Resource.Type is the join key: it selects the icon in icon_map.json, the layer
// that drives diagram layout, and the deploy stage that orders the runbook.
package model

// Resource is a single node in a design.
type Resource struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Label string `json:"label"`
	// Provider overrides the design's provider for this resource, so a single
	// design can span clouds. Empty means inherit from the design.
	Provider string         `json:"provider,omitempty"`
	Spec     map[string]any `json:"spec,omitempty"`
	// Status is the resource's observed health: "ok", "error", or empty when
	// unknown. Nothing sets "error" yet — real telemetry will — but the diagram and
	// the resource list already read it, so the affordance exists.
	Status string `json:"status,omitempty"`
}

// Connection is a directed edge between two resources.
type Connection struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// CostLine is one row of the cost breakdown.
type CostLine struct {
	Label  string  `json:"label"`
	Amount float64 `json:"amount"`
}

// Cost is the estimated monthly running cost.
type Cost struct {
	TotalUSDMonth float64    `json:"total_usd_month"`
	Lines         []CostLine `json:"lines"`
	// Ballpark is set when the figure is derived from an unknown footprint, so the
	// UI can say so rather than presenting a guess as a real number.
	Ballpark bool `json:"ballpark,omitempty"`
}

// Design is one architecture option, synthesised from the application's evidence.
// A model will later improve the judgement, but the shape is derived, not authored.
type Design struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Provider    string       `json:"provider"`
	Region      string       `json:"region"`
	Size        string       `json:"size,omitempty"`
	Summary     string       `json:"summary"`
	Resources   []Resource   `json:"resources"`
	Connections []Connection `json:"connections"`
	Pros        []string     `json:"pros"`
	Cons        []string     `json:"cons"`
	LockIn      []string     `json:"lock_in"`
	Assumptions []string     `json:"assumptions"`
	Cost        Cost         `json:"cost"`
}

// ResourceLabel resolves the display name for a resource, preferring the
// explicit label and falling back to the id.
func ResourceLabel(r Resource) string {
	if r.Label != "" {
		return r.Label
	}
	return r.ID
}
