// Package pipeline wires the stages together: analyse a repository into the
// store, derive requirements and designs from everything stored, and render the
// artifacts. main.go and the web handlers both go through here, so the demo, the
// -render mode and the running server can never drift apart.
//
// The stages are deliberately separable. Connecting a repository prepares it for
// review; designing it is a separate, explicit step, because with a model behind
// it that step costs money and should not run before the user has said what they
// need.
package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"sort"
	"strings"

	"github.com/bredwood/architectureos-prototype/internal/ai"
	"github.com/bredwood/architectureos-prototype/internal/analyze"
	"github.com/bredwood/architectureos-prototype/internal/catalog"
	"github.com/bredwood/architectureos-prototype/internal/diagram"
	"github.com/bredwood/architectureos-prototype/internal/icons"
	"github.com/bredwood/architectureos-prototype/internal/model"
	"github.com/bredwood/architectureos-prototype/internal/runbook"
	"github.com/bredwood/architectureos-prototype/internal/store"
	"github.com/bredwood/architectureos-prototype/internal/synth"
	"github.com/bredwood/architectureos-prototype/internal/tfgen"
)

// Artifacts is one design with everything rendered from it.
type Artifacts struct {
	Design    model.Design
	Diagram   template.HTML
	Terraform string
	Runbook   string
	Steps     []runbook.Step
}

// Options carries the optional model reviewer and a logger. A nil Reviewer means
// AI is off; a nil Logf falls back to the standard logger. ForceAI bypasses the
// caches, for an explicit "re-run".
type Options struct {
	Reviewer ai.Reviewer
	Logf     func(format string, args ...any)
	ForceAI  bool
}

func (o Options) logf(format string, args ...any) {
	if o.Logf != nil {
		o.Logf(format, args...)
		return
	}
	log.Printf(format, args...)
}

// AIOutcome reports what an AI step did: whether a request was made, and the
// tokens it took (from the fresh response, or the cached note on a hit).
type AIOutcome struct {
	Called           bool
	Model            string
	PromptTokens     int
	CompletionTokens int
}

// Connect analyses a repository on disk and stores it against a project. This is
// the only entry point into the pipeline that touches the filesystem, and it makes
// no model calls: connecting a repository is free.
func Connect(st *store.Store, projectID, path string) (model.Repository, error) {
	ev, err := analyze.Analyze(path)
	if err != nil {
		return model.Repository{}, err
	}

	repo := model.Repository{
		ProjectID:  projectID,
		Name:       ev.Repo,
		Source:     "local:" + ev.Root,
		AnalysedAt: ev.ScannedAt,
		Evidence:   ev,
	}
	if err := st.UpsertRepository(repo); err != nil {
		return model.Repository{}, err
	}
	if err := st.AppendEvent(projectID, "analysed",
		fmt.Sprintf("%s — %d service(s), %d datastore(s)", ev.Repo, len(ev.Services), len(ev.Datastores))); err != nil {
		return model.Repository{}, err
	}
	return repo, nil
}

// Prepare derives the requirements — and, with AI on, the requirements advice —
// and stops. It is what connecting a repository does, so the project becomes
// reviewable without spending a model call on designs the user has not asked for.
func Prepare(ctx context.Context, st *store.Store, project model.Project, provider, region string, opts Options) (model.Requirement, error) {
	repos, err := st.ListRepositories(project.ID)
	if err != nil {
		return model.Requirement{}, err
	}

	req := synth.Requirements(project.Name, provider, repos)
	if region != "" {
		req.Regions = []string{region}
	}
	req = applyAdvice(ctx, st, project, provider, req, opts)

	if len(repos) == 0 {
		return req, nil
	}
	if err := st.SaveRequirements(project.ID, req); err != nil {
		return model.Requirement{}, err
	}
	return req, nil
}

// GenerateDesigns is the explicit "design this" step: refresh the requirements,
// then produce the designs — the model's when AI is on, the tier policy when it
// is off — and persist everything rendered from them.
func GenerateDesigns(ctx context.Context, st *store.Store, cat *catalog.Catalog, im *icons.Map, project model.Project, provider, region string, opts Options) ([]Artifacts, error) {
	repos, err := st.ListRepositories(project.ID)
	if err != nil {
		return nil, err
	}
	if len(repos) == 0 {
		return nil, nil
	}

	req := synth.Requirements(project.Name, provider, repos)
	if region != "" {
		req.Regions = []string{region}
	}
	req = applyAdvice(ctx, st, project, provider, req, opts)

	if err := st.SaveRequirements(project.ID, req); err != nil {
		return nil, err
	}

	// The footprint comes from the brief. Unknown means a ballpark figure, which
	// the design carries so the UI can say so rather than implying precision.
	size, ballpark := catalog.SizeFor(project.DailyActiveUsers, project.BudgetUSDMonth)

	designs, aiDesigns, err := chooseDesigns(ctx, st, cat, im, project, provider, req, repos, size, ballpark, opts)
	switch {
	case err != nil && aiDesigns:
		// In production the model is the source of designs. A failure is surfaced,
		// never quietly replaced with the built-in tier policy.
		opts.logf("ai designs unavailable: %v", err)
		if e := st.AppendEvent(project.ID, "design-error", err.Error()); e != nil {
			return nil, e
		}
		if e := st.PruneDesigns(project.ID, nil); e != nil {
			return nil, e
		}
	case err != nil:
		return nil, err
	}

	var arts []Artifacts
	if len(designs) > 0 {
		// Every resource is assumed healthy until telemetry says otherwise; the
		// diagram and the resource list read this to show a status dot.
		for i := range designs {
			for j := range designs[i].Resources {
				if designs[i].Resources[j].Status == "" {
					designs[i].Resources[j].Status = "ok"
				}
			}
		}

		arts, err = Render(designs, cat, im)
		if err != nil {
			return nil, err
		}

		codes := make([]string, 0, len(arts))
		for _, a := range arts {
			id, err := st.SaveDesign(project.ID, a.Design)
			if err != nil {
				return nil, err
			}
			codes = append(codes, a.Design.ID)
			for kind, body := range map[model.ArtifactKind]string{
				model.ArtifactDiagram:   string(a.Diagram),
				model.ArtifactTerraform: a.Terraform,
				model.ArtifactRunbook:   a.Runbook,
			} {
				if err := st.SaveArtifact(id, kind, body); err != nil {
					return nil, err
				}
			}
		}
		// A design set can change shape (the model may give two options where the
		// policy had three), so anything no longer produced is removed.
		if err := st.PruneDesigns(project.ID, codes); err != nil {
			return nil, err
		}
		if err := st.AppendEvent(project.ID, "designed",
			fmt.Sprintf("%d designs for %d repositories", len(designs), len(repos))); err != nil {
			return nil, err
		}
	}

	// The recommendation is only a separate question when the designs came from
	// the policy; a model-built proposal carries its own recommendation.
	if opts.Reviewer != nil && !aiDesigns {
		_, outcome, err := AssessDesigns(ctx, st, project, provider, opts.Reviewer, opts.ForceAI)
		switch {
		case err != nil:
			opts.logf("ai assessment: %v", err)
		case outcome.Called:
			opts.logf("ai assessment: %s (%d in + %d out tokens)",
				outcome.Model, outcome.PromptTokens, outcome.CompletionTokens)
		}
	}

	return arts, nil
}

// applyAdvice asks the requirements question, when a reviewer can answer it.
func applyAdvice(ctx context.Context, st *store.Store, project model.Project, provider string, req model.Requirement, opts Options) model.Requirement {
	advisor, ok := opts.Reviewer.(ai.RequirementsAdvisor)
	if !ok {
		return req
	}

	advice, outcome, err := AdviseRequirements(ctx, st, project, provider, advisor, opts.ForceAI)
	if err != nil {
		opts.logf("ai requirements: %v", err)
		return req
	}
	if outcome.Called {
		opts.logf("ai requirements: %s (%d in + %d out tokens)",
			outcome.Model, outcome.PromptTokens, outcome.CompletionTokens)
	}

	applyRequirementAdvice(&req, advice)
	return req
}

// chooseDesigns returns the designs to render. When the model can propose them it
// is the only source: in production there is no built-in fallback, so a failure is
// returned and surfaced rather than quietly replaced with a tier approximation.
// The tier policy is used only when AI is off.
func chooseDesigns(ctx context.Context, st *store.Store, cat *catalog.Catalog, im *icons.Map, project model.Project, provider string, req model.Requirement, repos []model.Repository, size catalog.Size, ballpark bool, opts Options) ([]model.Design, bool, error) {
	if proposer, ok := opts.Reviewer.(ai.DesignsAdvisor); ok {
		proposed, outcome, err := ProposeDesigns(ctx, st, cat, im, project, provider, req, proposer, size, ballpark, opts.ForceAI)
		if err != nil {
			return nil, true, err
		}
		if len(proposed) == 0 {
			return nil, true, errors.New("the model proposed no usable designs")
		}
		if outcome.Called {
			opts.logf("ai designs: %s proposed %d designs (%d in + %d out tokens)",
				outcome.Model, len(proposed), outcome.PromptTokens, outcome.CompletionTokens)
		}
		return proposed, true, nil
	}

	designs, err := synth.Designs(req, repos, cat, im, size, ballpark)
	if err != nil {
		return nil, false, err
	}
	return designs, false, nil
}

// ProposeDesigns asks the model to design the architecture itself, constrained to
// the catalog vocabulary. The response is validated here — anything that cannot
// be drawn, priced or deployed is dropped — and cached by input hash.
func ProposeDesigns(ctx context.Context, st *store.Store, cat *catalog.Catalog, im *icons.Map, project model.Project, provider string, req model.Requirement, proposer ai.DesignsAdvisor, size catalog.Size, ballpark bool, force bool) ([]model.Design, AIOutcome, error) {
	repos, err := st.ListRepositories(project.ID)
	if err != nil {
		return nil, AIOutcome{}, err
	}
	if len(repos) == 0 {
		return nil, AIOutcome{}, nil
	}

	aiCtx, err := loadContext(st, project)
	if err != nil {
		return nil, AIOutcome{}, err
	}

	input := ai.BuildDesignsInput(project.Name, provider, repos, req, capabilities(cat, im), aiCtx)
	hash := input.Hash()

	if !force {
		if note, ok, err := st.LatestAINote(project.ID, model.AIKindDesigns); err != nil {
			return nil, AIOutcome{}, err
		} else if ok && note.InputHash == hash {
			var cached model.AIDesignNote
			if err := json.Unmarshal(note.Payload, &cached); err == nil && len(cached.Designs) > 0 {
				return cached.Designs, outcomeOf(note), nil
			}
		}
	}

	proposal, usage, err := proposer.ProposeDesigns(ctx, input)
	if err != nil {
		return nil, AIOutcome{}, err
	}

	designs := validateDesigns(proposal, req, im, cat, size, ballpark)
	if len(designs) == 0 {
		return nil, AIOutcome{}, errors.New("proposed no usable designs")
	}

	recommended := proposal.RecommendedDesign
	if !hasCode(designs, recommended) {
		recommended = designs[0].ID
	}

	note := model.AIDesignNote{
		Designs:           designs,
		RecommendedDesign: recommended,
		Confidence:        proposal.Confidence,
		Rationale:         proposal.Rationale,
		Risks:             proposal.Risks,
		Questions:         proposal.Questions,
		Notes:             proposal.Notes,
	}
	payload, err := json.Marshal(note)
	if err != nil {
		return nil, AIOutcome{}, err
	}
	if err := st.SaveAINote(project.ID, store.AINote{
		Kind:             model.AIKindDesigns,
		Model:            proposer.Name(),
		InputHash:        hash,
		PromptTokens:     usage.PromptTokens,
		CompletionTokens: usage.CompletionTokens,
		Payload:          payload,
	}); err != nil {
		return nil, AIOutcome{}, err
	}
	if err := st.AppendEvent(project.ID, "proposed",
		fmt.Sprintf("%s proposed %d designs", proposer.Name(), len(designs))); err != nil {
		return nil, AIOutcome{}, err
	}

	return designs, AIOutcome{
		Called:           true,
		Model:            proposer.Name(),
		PromptTokens:     usage.PromptTokens,
		CompletionTokens: usage.CompletionTokens,
	}, nil
}

// AdviseRequirements asks the model to refine the requirements from evidence. It
// reports whether a request was actually made: an unchanged input, or force=false
// against a cached note, makes no call. This is what keeps token use bounded —
// one request per change, never one per page view.
func AdviseRequirements(ctx context.Context, st *store.Store, project model.Project, provider string, advisor ai.RequirementsAdvisor, force bool) (model.AIRequirementAdvice, AIOutcome, error) {
	repos, err := st.ListRepositories(project.ID)
	if err != nil {
		return model.AIRequirementAdvice{}, AIOutcome{}, err
	}
	if len(repos) == 0 {
		return model.AIRequirementAdvice{}, AIOutcome{}, nil
	}

	aiCtx, err := loadContext(st, project)
	if err != nil {
		return model.AIRequirementAdvice{}, AIOutcome{}, err
	}

	input := ai.BuildRequirementsInput(project.Name, provider, repos, aiCtx)
	hash := input.Hash()

	if !force {
		if note, ok, err := st.LatestAINote(project.ID, model.AIKindRequirements); err != nil {
			return model.AIRequirementAdvice{}, AIOutcome{}, err
		} else if ok && note.InputHash == hash {
			var cached model.AIRequirementAdvice
			if err := json.Unmarshal(note.Payload, &cached); err == nil {
				return cached, outcomeOf(note), nil
			}
		}
	}

	aiAdvice, usage, err := advisor.AdviseRequirements(ctx, input)
	if err != nil {
		return model.AIRequirementAdvice{}, AIOutcome{}, err
	}

	advice := model.AIRequirementAdvice{
		Workload:     aiAdvice.Workload,
		PeakRPS:      aiAdvice.PeakRPS,
		DataClass:    aiAdvice.DataClass,
		Availability: aiAdvice.Availability,
		Questions:    aiAdvice.Questions,
		Notes:        aiAdvice.Notes,
	}
	payload, err := json.Marshal(advice)
	if err != nil {
		return model.AIRequirementAdvice{}, AIOutcome{}, err
	}
	if err := st.SaveAINote(project.ID, store.AINote{
		Kind:             model.AIKindRequirements,
		Model:            advisor.Name(),
		InputHash:        hash,
		PromptTokens:     usage.PromptTokens,
		CompletionTokens: usage.CompletionTokens,
		Payload:          payload,
	}); err != nil {
		return model.AIRequirementAdvice{}, AIOutcome{}, err
	}
	if err := st.AppendEvent(project.ID, "advised",
		fmt.Sprintf("%s derived the requirements", advisor.Name())); err != nil {
		return model.AIRequirementAdvice{}, AIOutcome{}, err
	}

	return advice, AIOutcome{
		Called:           true,
		Model:            advisor.Name(),
		PromptTokens:     usage.PromptTokens,
		CompletionTokens: usage.CompletionTokens,
	}, nil
}

// AssessDesigns asks the model to recommend one of a project's designs. Caching
// works exactly as it does for AdviseRequirements.
func AssessDesigns(ctx context.Context, st *store.Store, project model.Project, provider string, reviewer ai.Reviewer, force bool) (model.AIRecommendation, AIOutcome, error) {
	repos, err := st.ListRepositories(project.ID)
	if err != nil {
		return model.AIRecommendation{}, AIOutcome{}, err
	}
	stored, err := st.Designs(project.ID)
	if err != nil {
		return model.AIRecommendation{}, AIOutcome{}, err
	}
	if len(repos) == 0 || len(stored) == 0 {
		return model.AIRecommendation{}, AIOutcome{}, nil
	}

	designs := make([]model.Design, 0, len(stored))
	for _, d := range stored {
		designs = append(designs, d.Design)
	}

	aiCtx, err := loadContext(st, project)
	if err != nil {
		return model.AIRecommendation{}, AIOutcome{}, err
	}

	input := ai.BuildInput(project.Name, provider, repos, designs, aiCtx)
	hash := input.Hash()

	if !force {
		if note, ok, err := st.LatestAINote(project.ID, model.AIKindRecommendation); err != nil {
			return model.AIRecommendation{}, AIOutcome{}, err
		} else if ok && note.InputHash == hash {
			var cached model.AIRecommendation
			if err := json.Unmarshal(note.Payload, &cached); err == nil {
				return cached, outcomeOf(note), nil
			}
		}
	}

	review, usage, err := reviewer.Review(ctx, input)
	if err != nil {
		return model.AIRecommendation{}, AIOutcome{}, err
	}

	rec := model.AIRecommendation{
		RecommendedDesign: review.RecommendedDesign,
		Confidence:        review.Confidence,
		Rationale:         review.Rationale,
		Questions:         review.Questions,
		Risks:             review.Risks,
		Notes:             review.Notes,
	}
	payload, err := json.Marshal(rec)
	if err != nil {
		return model.AIRecommendation{}, AIOutcome{}, err
	}
	if err := st.SaveAINote(project.ID, store.AINote{
		Kind:             model.AIKindRecommendation,
		Model:            reviewer.Name(),
		InputHash:        hash,
		PromptTokens:     usage.PromptTokens,
		CompletionTokens: usage.CompletionTokens,
		Payload:          payload,
	}); err != nil {
		return model.AIRecommendation{}, AIOutcome{}, err
	}
	if err := st.AppendEvent(project.ID, "assessed",
		fmt.Sprintf("%s recommended design %s", reviewer.Name(), rec.RecommendedDesign)); err != nil {
		return model.AIRecommendation{}, AIOutcome{}, err
	}

	return rec, AIOutcome{
		Called:           true,
		Model:            reviewer.Name(),
		PromptTokens:     usage.PromptTokens,
		CompletionTokens: usage.CompletionTokens,
	}, nil
}

// RequirementAdvice reads the stored requirements advice, if any.
func RequirementAdvice(st *store.Store, projectID string) (model.AIRequirementAdvice, AIOutcome, bool, error) {
	note, ok, err := st.LatestAINote(projectID, model.AIKindRequirements)
	if err != nil || !ok {
		return model.AIRequirementAdvice{}, AIOutcome{}, false, err
	}
	var advice model.AIRequirementAdvice
	if err := json.Unmarshal(note.Payload, &advice); err != nil {
		return model.AIRequirementAdvice{}, AIOutcome{}, false, err
	}
	return advice, outcomeOf(note), true, nil
}

// Recommendation reads the stored recommendation, preferring a design proposal
// (which carries its own recommendation) over a standalone assessment.
func Recommendation(st *store.Store, projectID string) (model.AIRecommendation, AIOutcome, bool, error) {
	if note, ok, err := st.LatestAINote(projectID, model.AIKindDesigns); err != nil {
		return model.AIRecommendation{}, AIOutcome{}, false, err
	} else if ok {
		var stored model.AIDesignNote
		if err := json.Unmarshal(note.Payload, &stored); err != nil {
			return model.AIRecommendation{}, AIOutcome{}, false, err
		}
		return model.AIRecommendation{
			RecommendedDesign: stored.RecommendedDesign,
			Confidence:        stored.Confidence,
			Rationale:         stored.Rationale,
			Questions:         stored.Questions,
			Risks:             stored.Risks,
			Notes:             stored.Notes,
		}, outcomeOf(note), true, nil
	}

	note, ok, err := st.LatestAINote(projectID, model.AIKindRecommendation)
	if err != nil || !ok {
		return model.AIRecommendation{}, AIOutcome{}, false, err
	}
	var rec model.AIRecommendation
	if err := json.Unmarshal(note.Payload, &rec); err != nil {
		return model.AIRecommendation{}, AIOutcome{}, false, err
	}
	return rec, outcomeOf(note), true, nil
}

// Render turns designs into diagrams, parse-checked Terraform and runbooks.
func Render(designs []model.Design, cat *catalog.Catalog, im *icons.Map) ([]Artifacts, error) {
	out := make([]Artifacts, 0, len(designs))

	for _, d := range designs {
		svg, err := diagram.Render(d, im)
		if err != nil {
			return nil, fmt.Errorf("design %s diagram: %w", d.ID, err)
		}
		hcl, err := tfgen.Generate(d, cat)
		if err != nil {
			return nil, fmt.Errorf("design %s terraform: %w", d.ID, err)
		}
		plan := runbook.Build(d, cat)

		out = append(out, Artifacts{
			Design:    d,
			Diagram:   template.HTML(svg),
			Terraform: hcl,
			Runbook:   runbook.Markdown(d, plan),
			Steps:     plan.Steps,
		})
	}

	return out, nil
}

// ---- validation of model-proposed designs ----------------------------------

// validateDesigns turns a model proposal into designs the rest of the pipeline
// can render. Every resource type must be a known capability, ids must be unique
// (Terraform addresses depend on it), and cost is computed from the catalog
// rather than trusted from the model.
func validateDesigns(proposal ai.DesignProposal, req model.Requirement, im *icons.Map, cat *catalog.Catalog, size catalog.Size, ballpark bool) []model.Design {
	region := ""
	if len(req.Regions) > 0 {
		region = req.Regions[0]
	}

	out := make([]model.Design, 0, len(proposal.Designs))
	used := map[string]bool{}

	for i, p := range proposal.Designs {
		code := designCode(p.ID, i, used)
		used[code] = true

		design := model.Design{
			ID:          code,
			Name:        firstNonEmpty(p.Name, "Design "+code),
			Provider:    req.Provider,
			Region:      region,
			Summary:     p.Summary,
			Pros:        p.Pros,
			Cons:        p.Cons,
			Assumptions: p.Assumptions,
		}

		seen := map[string]int{}
		for _, pr := range p.Resources {
			service, ok := cat.Service(pr.Type)
			if !ok {
				continue // not a capability we know
			}
			if _, drawable := im.Icons[pr.Type]; !drawable {
				continue // not a capability we can draw
			}
			label := firstNonEmpty(pr.Label, service.Label, pr.Type)
			design.Resources = append(design.Resources, model.Resource{
				ID:    uniqueID(tfgen.Sanitize(label), seen),
				Type:  pr.Type,
				Label: label,
			})
		}
		if len(design.Resources) == 0 {
			continue
		}

		design.Connections = synth.Wire(design.Resources)
		design.LockIn = lockIn(design, cat)
		cat.Estimate(&design, size, ballpark)
		out = append(out, design)
	}

	return out
}

// capabilities is the closed vocabulary the model may draw from: every ability
// that is both known to the catalog and drawable, resolved from the cache.
func capabilities(cat *catalog.Catalog, im *icons.Map) []ai.CapabilityInput {
	services := cat.Services()
	out := make([]ai.CapabilityInput, 0, len(services))
	for _, s := range services {
		if _, drawable := im.Icons[s.Type]; !drawable {
			continue
		}
		out = append(out, ai.CapabilityInput{Type: s.Type, Label: s.Label, Layer: s.Layer})
	}
	return out
}

func hasCode(designs []model.Design, code string) bool {
	for _, d := range designs {
		if d.ID == code {
			return true
		}
	}
	return false
}

// designCode keeps the model's short id when it is usable, and otherwise assigns
// the next free code, so two designs never collide.
func designCode(id string, index int, used map[string]bool) string {
	id = strings.ToUpper(strings.TrimSpace(id))
	if id != "" && len(id) <= 3 && isCode(id) && !used[id] {
		return id
	}
	for i := index; ; i++ {
		candidate := string(rune('A' + i%26))
		if !used[candidate] {
			return candidate
		}
	}
}

func isCode(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// uniqueID makes a base identifier unique within one design, since two resources
// must not share a Terraform address.
func uniqueID(base string, seen map[string]int) string {
	if base == "" {
		base = "resource"
	}
	seen[base]++
	if seen[base] == 1 {
		return base
	}
	return fmt.Sprintf("%s_%d", base, seen[base])
}

// lockIn collects the distinct lock-in notes of a design's capabilities, read from
// the cached service records.
func lockIn(d model.Design, cat *catalog.Catalog) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range d.Resources {
		service, ok := cat.Service(r.Type)
		if !ok || service.LockIn == "" || seen[service.LockIn] {
			continue
		}
		seen[service.LockIn] = true
		out = append(out, service.LockIn)
	}
	sort.Strings(out)
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// applyRequirementAdvice merges the model's reading into the derived
// requirement. Only fields it actually returned are applied; empties leave the
// deterministic default in place.
func applyRequirementAdvice(req *model.Requirement, adv model.AIRequirementAdvice) {
	if adv.Workload != "" {
		req.Workload = adv.Workload
	}
	if adv.DataClass != "" {
		req.DataClass = adv.DataClass
	}
	if adv.Availability != "" {
		req.Availability = adv.Availability
	}
	if adv.PeakRPS > 0 {
		req.PeakRPS = adv.PeakRPS
	}
	if len(adv.Questions) > 0 {
		req.OpenQuestions = adv.Questions
	}
}

func outcomeOf(n store.AINote) AIOutcome {
	return AIOutcome{
		Model:            n.Model,
		PromptTokens:     n.PromptTokens,
		CompletionTokens: n.CompletionTokens,
	}
}

// contextOf is the user-supplied half of the input: the brief plus their answers.
// Zero values are sent as absent, so the model is told nothing rather than zero,
// and answers are sorted so the hash is stable.
func contextOf(p model.Project, answers map[string]string) ai.Context {
	ctx := ai.Context{
		Brief: ai.Brief{BudgetUSDMonth: p.BudgetUSDMonth, DailyActiveUsers: p.DailyActiveUsers},
	}

	questions := make([]string, 0, len(answers))
	for q := range answers {
		questions = append(questions, q)
	}
	sort.Strings(questions)

	for _, q := range questions {
		if strings.TrimSpace(answers[q]) == "" {
			continue
		}
		ctx.Answers = append(ctx.Answers, ai.Answer{Question: q, Answer: answers[q]})
	}
	return ctx
}

// loadContext reads what the user has told us, so every question benefits from it.
func loadContext(st *store.Store, p model.Project) (ai.Context, error) {
	answers, err := st.Answers(p.ID)
	if err != nil {
		return ai.Context{}, err
	}
	return contextOf(p, answers), nil
}
