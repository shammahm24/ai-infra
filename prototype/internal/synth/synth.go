// Package synth turns evidence into requirements and requirements into designs.
//
// Designs are computed, not authored. The application's evidence decides which
// capabilities a design must contain — a Postgres client implies a relational
// store, an exposed port implies compute and an entry point. The tier only
// decides how much resilience to buy on top and which supporting capabilities to
// add. That split is what keeps this from being a fixture: change the repository,
// and the design changes with it.
//
// A model will later improve the judgement here — choosing patterns, asking
// better questions, writing the prose. It will not replace the pipeline.
package synth

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/bredwood/architectureos-prototype/internal/catalog"
	"github.com/bredwood/architectureos-prototype/internal/icons"
	"github.com/bredwood/architectureos-prototype/internal/model"
)

//go:embed tiers.json
var tiersRaw []byte

// Tier is an architectural policy: how much resilience to buy and what to add.
type Tier struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Summary string   `json:"summary"`
	Compute string   `json:"compute"`
	Add     []string `json:"add"`
	MultiAZ bool     `json:"multi_az"`
}

type tierFile struct {
	Tiers []Tier `json:"tiers"`
}

// LoadTiers parses the embedded tier policy.
func LoadTiers() ([]Tier, error) {
	var f tierFile
	if err := json.Unmarshal(tiersRaw, &f); err != nil {
		return nil, fmt.Errorf("parsing tiers.json: %w", err)
	}
	if len(f.Tiers) == 0 {
		return nil, fmt.Errorf("tiers.json defines no tiers")
	}
	return f.Tiers, nil
}

// datastoreCapability maps an analysed datastore to the capability that satisfies it.
var datastoreCapability = map[string]string{
	"postgresql": "data.relational_postgres",
	"relational": "data.relational_postgres",
	"mysql":      "data.relational_mysql",
	"document":   "data.document",
	"cache":      "data.cache",
}

var messagingCapability = map[string]string{
	"queue":     "messaging.queue",
	"streaming": "data.streaming",
}

// resourceIDs names each capability's node so connections can be wired by rule.
var resourceIDs = map[string]string{
	"platform.network":          "vpc",
	"platform.secrets":          "secrets",
	"platform.logging":          "logs",
	"platform.monitoring":       "alerts",
	"platform.iam":              "iam",
	"compute.registry":          "registry",
	"edge.dns":                  "dns",
	"edge.load_balancer":        "alb",
	"edge.cdn":                  "cdn",
	"edge.waf":                  "waf",
	"compute.container_service": "service",
	"compute.kubernetes":        "cluster",
	"data.relational_postgres":  "database",
	"data.relational_mysql":     "database",
	"data.document":             "documents",
	"data.cache":                "cache",
	"data.object_storage":       "assets",
	"data.streaming":            "stream",
	"messaging.queue":           "queue",
	"messaging.pubsub":          "topic",
	"messaging.event_bus":       "events",
	"external.client":           "client",
}

// Requirements derives what the application needs. Everything inferable is
// inferred from evidence; everything that cannot be known from code is asked
// rather than assumed.
func Requirements(app, provider string, repos []model.Repository) model.Requirement {
	if provider == "" {
		provider = "aws"
	}

	req := model.Requirement{
		App:          app,
		Provider:     provider,
		Regions:      []string{"eu-west-1"},
		DataClass:    "unknown",
		Availability: "99.9",
	}

	httpCount, staticCount, workerCount := 0, 0, 0
	seen := map[string]bool{}

	for _, repo := range repos {
		ev := repo.Evidence
		stateful := len(ev.Datastores) > 0

		if len(ev.Signals) > 0 {
			req.Basis = append(req.Basis, fmt.Sprintf("%s — %s", repo.Name, strings.Join(ev.Signals, "; ")))
		}

		for _, s := range ev.Services {
			key := repo.Name + "/" + s.Name
			if seen[key] {
				continue
			}
			seen[key] = true

			switch s.Kind {
			case "static_site":
				staticCount++
			case "worker":
				workerCount++
			default:
				httpCount++
			}

			req.Components = append(req.Components, model.Component{
				Name: s.Name, Repo: repo.Name, Kind: s.Kind, Stateful: stateful,
			})
		}
	}

	switch {
	case httpCount > 0:
		req.Workload = "http_api"
	case workerCount > 0:
		req.Workload = "worker"
	case staticCount > 0:
		req.Workload = "static_site"
		req.Availability = "99"
	default:
		req.Workload = "http_api"
	}

	// These are the questions the code genuinely cannot answer. Asking is the
	// point: the product's job is to narrow what it does not know, not to guess.
	req.OpenQuestions = append(req.OpenQuestions,
		"Expected peak traffic? Nothing in the repositories indicates load.",
		"Does the application store personal or regulated data? This decides the data-tier controls.",
		"What availability target must this meet? 99.9% is assumed for a multi-service application.",
	)

	return req
}

type needs struct {
	datastores map[string]bool
	messaging  map[string]bool
	hasHTTP    bool
	hasStatic  bool
}

func needsFrom(repos []model.Repository) needs {
	n := needs{datastores: map[string]bool{}, messaging: map[string]bool{}}

	for _, repo := range repos {
		for _, ds := range repo.Evidence.Datastores {
			if cap, ok := datastoreCapability[ds]; ok {
				n.datastores[cap] = true
			}
		}
		for _, m := range repo.Evidence.Messaging {
			if cap, ok := messagingCapability[m]; ok {
				n.messaging[cap] = true
			}
		}
		for _, s := range repo.Evidence.Services {
			switch s.Kind {
			case "static_site":
				n.hasStatic = true
			default:
				n.hasHTTP = true
			}
		}
	}

	return n
}

// Designs synthesises one design per tier from the application's evidence, priced
// at the footprint the brief implies.
func Designs(req model.Requirement, repos []model.Repository, cat *catalog.Catalog, iconMap *icons.Map, size catalog.Size, ballpark bool) ([]model.Design, error) {
	tiers, err := LoadTiers()
	if err != nil {
		return nil, err
	}

	n := needsFrom(repos)
	designs := make([]model.Design, 0, len(tiers))

	for i, tier := range tiers {
		d := build(req, n, tier, i, cat)
		cat.Estimate(&d, size, ballpark)
		designs = append(designs, d)
	}

	completeness := make(map[string]string) // capability -> label, for "missing" notes
	for _, d := range designs {
		for _, r := range d.Resources {
			if _, ok := completeness[r.Type]; !ok {
				if res, resolveErr := iconMap.Resolve(r.Type, d.Provider); resolveErr == nil {
					completeness[r.Type] = res.Label
				}
			}
		}
	}

	for i := range designs {
		annotate(&designs[i], completeness, cat)
	}

	return designs, nil
}

func build(req model.Requirement, n needs, tier Tier, index int, cat *catalog.Catalog) model.Design {
	wanted := map[string]bool{
		"platform.network": true,
		"platform.secrets": true,
	}
	for _, cap := range tier.Add {
		wanted[cap] = true
	}
	for cap := range n.datastores {
		wanted[cap] = true
	}
	for cap := range n.messaging {
		wanted[cap] = true
	}
	if n.hasHTTP {
		wanted[tier.Compute] = true
		wanted["edge.load_balancer"] = true
		wanted["edge.dns"] = true
	}
	if n.hasStatic {
		wanted["data.object_storage"] = true
	}

	types := make([]string, 0, len(wanted))
	for t := range wanted {
		types = append(types, t)
	}
	// Order by deploy stage so the resource list reads in the order it is applied.
	sort.Slice(types, func(i, j int) bool {
		ri, rj := cat.StageRank(types[i]), cat.StageRank(types[j])
		if ri != rj {
			return ri < rj
		}
		return types[i] < types[j]
	})

	primary := primaryComponent(req)

	design := model.Design{
		ID:       string(rune('A' + index)),
		Name:     tier.Label,
		Provider: req.Provider,
		Region:   req.Regions[0],
		Summary: fmt.Sprintf("%s Derived from %d %s across %d %s.", tier.Summary,
			len(req.Components), plural(len(req.Components), "component", "components"),
			countRepos(req), plural(countRepos(req), "repository", "repositories")),
		Assumptions: []string{
			fmt.Sprintf("%d component(s) from the analysed repositories", len(req.Components)),
			"traffic unknown — sized for a small production footprint",
			"single region " + req.Regions[0],
		},
	}

	for _, t := range types {
		id, ok := resourceIDs[t]
		if !ok {
			id = strings.ReplaceAll(strings.TrimPrefix(t, "data."), ".", "-")
		}
		label := id
		if t == tier.Compute && primary != "" {
			label = primary
		}
		if t == "data.object_storage" && n.hasStatic {
			label = "assets"
		}

		r := model.Resource{ID: id, Type: t, Label: label}
		if tier.MultiAZ && isDatabase(t) {
			r.Spec = map[string]any{"multi_az": true}
		}
		design.Resources = append(design.Resources, r)
	}

	design.Connections = Wire(design.Resources)
	return design
}

// Wire derives a design's topology from the capabilities it contains, rather
// than from anything declared: the public path runs from DNS, through an optional
// CDN, to the load balancer and the compute layer, and compute reaches everything
// it depends on. It is rule-based, so a diagram is drawn the same way whether the
// design came from a tier or from the model.
func Wire(resources []model.Resource) []model.Connection {
	compute, ok := computeNode(resources)
	if !ok {
		return nil
	}

	byType := make(map[string]model.Resource, len(resources))
	for _, r := range resources {
		if _, seen := byType[r.Type]; !seen {
			byType[r.Type] = r
		}
	}
	idOf := func(t string) string { return byType[t].ID }

	var conns []model.Connection
	add := func(from, to string) {
		if from != "" && to != "" {
			conns = append(conns, model.Connection{From: from, To: to})
		}
	}

	if cdn := idOf("edge.cdn"); cdn != "" {
		add(idOf("edge.dns"), cdn)
		add(cdn, idOf("edge.load_balancer"))
	} else {
		add(idOf("edge.dns"), idOf("edge.load_balancer"))
	}
	add(idOf("edge.load_balancer"), compute.ID)

	for _, r := range resources {
		if isWiredToCompute(r.Type) {
			add(compute.ID, r.ID)
		}
	}
	add(idOf("compute.registry"), compute.ID)
	add(idOf("platform.iam"), compute.ID)
	add(idOf("platform.monitoring"), compute.ID)

	sort.Slice(conns, func(i, j int) bool {
		if conns[i].From != conns[j].From {
			return conns[i].From < conns[j].From
		}
		return conns[i].To < conns[j].To
	})

	return conns
}

// computeNode is the deployable compute layer a design is built around. A
// registry is compute-adjacent, not compute.
func computeNode(resources []model.Resource) (model.Resource, bool) {
	for _, r := range resources {
		if strings.HasPrefix(r.Type, "compute.") && r.Type != "compute.registry" {
			return r, true
		}
	}
	return model.Resource{}, false
}

// isWiredToCompute reports whether the compute layer connects to a capability:
// everything stateful, plus the secrets and logging it reads and writes.
func isWiredToCompute(t string) bool {
	return t == "data.object_storage" || isDatabase(t) ||
		strings.HasPrefix(t, "messaging.") || t == "platform.secrets" || t == "platform.logging"
}

// annotate writes the tradeoff prose from what the design does and does not
// contain, so the arguments follow the architecture instead of being fixed text.
func annotate(d *model.Design, completeness map[string]string, cat *catalog.Catalog) {
	present := map[string]bool{}
	for _, r := range d.Resources {
		present[r.Type] = true
	}

	if hasMultiAZ(d) {
		d.Pros = append(d.Pros, "database runs across two availability zones")
	} else {
		d.Cons = append(d.Cons, "database is single-zone, so a zone failure takes it down")
	}
	if present["edge.cdn"] {
		d.Pros = append(d.Pros, "static assets are served from the edge rather than the origin")
	}
	if present["messaging.queue"] {
		d.Pros = append(d.Pros, "a queue decouples background work from request handling")
	}
	if !present["platform.monitoring"] {
		d.Cons = append(d.Cons, "no monitoring or alerting in this option")
	}

	// Anything a more complete option includes is an honest tradeoff here.
	missing := make([]string, 0)
	for t, label := range completeness {
		if !present[t] && !isExternal(t) {
			missing = append(missing, label)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		d.Cons = append(d.Cons, "does not include "+strings.ToLower(strings.Join(missing, ", ")))
	}

	seenLock := map[string]bool{}
	for _, r := range d.Resources {
		entry, ok := cat.Entry(r.Type)
		if !ok || entry.LockIn == "" || seenLock[entry.LockIn] {
			continue
		}
		seenLock[entry.LockIn] = true
		d.LockIn = append(d.LockIn, entry.LockIn)
	}
	sort.Strings(d.LockIn)
}

func hasMultiAZ(d *model.Design) bool {
	for _, r := range d.Resources {
		if isDatabase(r.Type) {
			if v, ok := r.Spec["multi_az"].(bool); ok && v {
				return true
			}
		}
	}
	return false
}

func isDatabase(t string) bool {
	return strings.HasPrefix(t, "data.") && t != "data.object_storage"
}

func isExternal(t string) bool { return strings.HasPrefix(t, "external.") }

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func primaryComponent(req model.Requirement) string {
	for _, c := range req.Components {
		if c.Kind == "http_api" {
			return c.Name
		}
	}
	if len(req.Components) > 0 {
		return req.Components[0].Name
	}
	return ""
}

func countRepos(req model.Requirement) int {
	seen := map[string]bool{}
	for _, c := range req.Components {
		seen[c.Repo] = true
	}
	if len(seen) == 0 {
		return 1
	}
	return len(seen)
}
