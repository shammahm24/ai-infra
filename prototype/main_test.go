package main

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/bredwood/architectureos-prototype/internal/ai"
	"github.com/bredwood/architectureos-prototype/internal/analyze"
	"github.com/bredwood/architectureos-prototype/internal/catalog"
	"github.com/bredwood/architectureos-prototype/internal/diagram"
	"github.com/bredwood/architectureos-prototype/internal/icons"
	"github.com/bredwood/architectureos-prototype/internal/model"
	"github.com/bredwood/architectureos-prototype/internal/pipeline"
	"github.com/bredwood/architectureos-prototype/internal/runbook"
	"github.com/bredwood/architectureos-prototype/internal/store"
	"github.com/bredwood/architectureos-prototype/internal/synth"
	"github.com/bredwood/architectureos-prototype/internal/tfgen"
)

func load(t *testing.T) (*icons.Map, *catalog.Catalog) {
	t.Helper()

	iconMap, err := icons.Load()
	if err != nil {
		t.Fatalf("icons.Load: %v", err)
	}
	if issues := iconMap.Validate(); len(issues) > 0 {
		t.Fatalf("icon map is broken, these would render as empty nodes: %v", issues)
	}

	cat, err := catalog.Load(iconMap)
	if err != nil {
		t.Fatalf("catalog.Load: %v", err)
	}
	return iconMap, cat
}

func testRoots() []string {
	return []string{
		filepath.Join("testdata", "checkout-api"),
		filepath.Join("testdata", "web-frontend"),
	}
}

// testRepos analyses the on-disk fixtures, exactly as the server does, so the
// tests never depend on hand-authored designs.
func testRepos(t *testing.T) []model.Repository {
	t.Helper()

	var repos []model.Repository
	for _, root := range testRoots() {
		ev, err := analyze.Analyze(root)
		if err != nil {
			t.Fatalf("analyze %s: %v", root, err)
		}
		if want := filepath.Base(root); ev.Repo != want {
			t.Errorf("analysed %s as repo %q, want %q", root, ev.Repo, want)
		}
		repos = append(repos, model.Repository{
			ProjectID:  "prj_test",
			Name:       ev.Repo,
			Source:     "local:" + ev.Root,
			AnalysedAt: ev.ScannedAt,
			Evidence:   ev,
		})
	}
	return repos
}

func designsFor(t *testing.T, repos []model.Repository, provider string) (*icons.Map, *catalog.Catalog, []model.Design) {
	t.Helper()

	iconMap, cat := load(t)
	req := synth.Requirements("test", provider, repos)
	designs, err := synth.Designs(req, repos, cat, iconMap, catalog.SizeSmall, true)
	if err != nil {
		t.Fatalf("synth.Designs: %v", err)
	}
	return iconMap, cat, designs
}

// TestAnalyzeDerivesCapabilities pins the analyzer's conclusions: a Postgres
// client means a relational datastore, an exposed port means a service, and a
// manifest of env keys means secrets. Each conclusion carries a stated signal.
func TestAnalyzeDerivesCapabilities(t *testing.T) {
	repos := testRepos(t)
	byName := map[string]model.Evidence{}
	for _, r := range repos {
		byName[r.Name] = r.Evidence
	}

	api, ok := byName["checkout-api"]
	if !ok {
		t.Fatalf("checkout-api was not analysed: %v", byName)
	}
	if !contains(api.Datastores, "postgresql") || !contains(api.Datastores, "cache") {
		t.Errorf("checkout-api datastores = %v, want postgresql and cache", api.Datastores)
	}
	if !contains(api.Messaging, "queue") {
		t.Errorf("checkout-api messaging = %v, want queue", api.Messaging)
	}
	if !contains(api.ThirdParty, "stripe") {
		t.Errorf("checkout-api third party = %v, want stripe", api.ThirdParty)
	}
	if len(api.ConfigKeys) == 0 {
		t.Error("checkout-api env keys were not collected")
	}
	if len(api.Services) != 1 || api.Services[0].Port != 3000 {
		t.Errorf("checkout-api services = %+v, want one service on :3000", api.Services)
	}
	if len(api.Signals) == 0 {
		t.Error("analyzer recorded no signals to justify its conclusions")
	}

	web, ok := byName["web-frontend"]
	if !ok {
		t.Fatalf("web-frontend was not analysed: %v", byName)
	}
	if len(web.Services) != 1 || web.Services[0].Kind != "static_site" {
		t.Errorf("web-frontend services = %+v, want a single static_site", web.Services)
	}
}

// TestPipelineRenders walks the whole stage: an analysed project in, one design
// per tier out, each with a diagram, parse-checked Terraform and a runbook.
func TestPipelineRenders(t *testing.T) {
	repos := testRepos(t)
	iconMap, cat, designs := designsFor(t, repos, "aws")

	if len(designs) != 3 {
		t.Fatalf("want one design per tier (3), got %d", len(designs))
	}

	views, err := pipeline.Render(designs, cat, iconMap)
	if err != nil {
		t.Fatalf("pipeline.Render: %v", err)
	}

	for _, v := range views {
		svg := string(v.Diagram)
		if !strings.Contains(svg, "<svg") || !strings.Contains(svg, "</svg>") {
			t.Errorf("design %s: diagram is not an svg document", v.Design.ID)
		}
		if !strings.Contains(svg, "<image") {
			t.Errorf("design %s: diagram rendered no icons", v.Design.ID)
		}
		if !strings.Contains(v.Terraform, "resource ") {
			t.Errorf("design %s: terraform has no resource blocks", v.Design.ID)
		}
		// tfgen parses its own output, so reaching here means the HCL is valid.
		if len(v.Steps) < 3 {
			t.Errorf("design %s: runbook has only %d steps", v.Design.ID, len(v.Steps))
		}
		if v.Runbook == "" {
			t.Errorf("design %s: runbook markdown was not rendered", v.Design.ID)
		}
		if v.Design.Cost.TotalUSDMonth <= 0 {
			t.Errorf("design %s: cost was not estimated", v.Design.ID)
		}
		if !hasType(v.Design, "data.object_storage") {
			t.Errorf("design %s: a static repository should add object storage", v.Design.ID)
		}
	}
}

// TestMissingIconRendersAsLabelledBox pins the rule that a capability without an
// icon shows its name rather than borrowing another service's artwork.
func TestMissingIconRendersAsLabelledBox(t *testing.T) {
	iconMap, _ := load(t)

	resolved, err := iconMap.Resolve("external.client", "aws")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if resolved.IconURL != "" {
		t.Fatalf("precondition failed: external.client unexpectedly has an icon (%s)", resolved.IconURL)
	}

	design := model.Design{
		ID:       "test",
		Name:     "no-icon",
		Provider: "aws",
		Region:   "eu-west-1",
		Resources: []model.Resource{
			{ID: "users", Type: "external.client", Label: "browser"},
		},
	}

	svg, err := diagram.Render(design, iconMap)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	if strings.Contains(svg, "<image") {
		t.Error("a capability with no icon should not render an <image>")
	}
	if !strings.Contains(svg, "browser") {
		t.Error("a capability with no icon should still render its label")
	}
}

// TestRunbookOrdersByDependency pins the ordering rule: nothing is deployed
// before the layer it depends on.
func TestRunbookOrdersByDependency(t *testing.T) {
	repos := testRepos(t)
	_, cat, designs := designsFor(t, repos, "aws")

	plan := runbook.Build(designs[1], cat)

	if len(plan.Steps) == 0 || plan.Steps[0].Title != "Initialise" {
		t.Fatalf("runbook should start with Initialise, got %+v", plan.Steps)
	}

	index := make(map[string]int, len(plan.Steps))
	for i, s := range plan.Steps {
		index[s.Title] = i
	}

	order := []string{"Foundation", "Data", "Messaging", "Compute", "Edge", "Observability"}
	last := -1
	for _, stage := range order {
		at, ok := index[stage]
		if !ok {
			continue // a design may not use every stage
		}
		if at <= last {
			t.Errorf("stage %s appears before an earlier stage; order is %v", stage, plan.Steps)
		}
		last = at
	}

	// Every step must be actionable and reversible.
	for _, s := range plan.Steps {
		if len(s.Commands) == 0 {
			t.Errorf("step %q has no commands", s.Title)
		}
		if s.Rollback == "" {
			t.Errorf("step %q has no rollback", s.Title)
		}
	}
}

// TestRunbookVerifyMatchesCompute pins that the compute-stage check names the
// service the design actually uses, rather than a fixed one.
func TestRunbookVerifyMatchesCompute(t *testing.T) {
	repos := testRepos(t)
	_, cat, designs := designsFor(t, repos, "aws")

	for _, d := range designs {
		plan := runbook.Build(d, cat)
		for _, s := range plan.Steps {
			if s.Title != "Compute" {
				continue
			}
			joined := strings.Join(s.Verify, " ")
			if hasType(d, "compute.kubernetes") {
				if !strings.Contains(joined, "eks describe-cluster") {
					t.Errorf("design %s uses Kubernetes but does not verify with EKS: %v", d.ID, s.Verify)
				}
				continue
			}
			if !strings.Contains(joined, "ecs describe-clusters") {
				t.Errorf("design %s uses managed containers but does not verify with ECS: %v", d.ID, s.Verify)
			}
		}
	}
}

// TestTerraformReferencesResolve catches the defect class where a snippet
// references a resource the design never creates. hclparse only checks syntax,
// so a dangling reference parses cleanly and still breaks a real apply.
func TestTerraformReferencesResolve(t *testing.T) {
	repos := testRepos(t)
	_, cat, designs := designsFor(t, repos, "aws")

	reference := regexp.MustCompile(`\b(aws_[a-z0-9_]+)\.([a-z0-9_]+)\.`)
	declaration := regexp.MustCompile(`resource\s+"([^"]+)"\s+"([^"]+)"`)

	for _, d := range designs {
		hcl, err := tfgen.Generate(d, cat)
		if err != nil {
			t.Fatalf("design %s: %v", d.ID, err)
		}

		declared := make(map[string]bool)
		for _, m := range declaration.FindAllStringSubmatch(hcl, -1) {
			declared[m[1]+"."+m[2]] = true
		}

		for _, m := range reference.FindAllStringSubmatch(hcl, -1) {
			ref := m[1] + "." + m[2]
			if !declared[ref] {
				t.Errorf("design %s references %s, which it never declares", d.ID, ref)
			}
		}
	}
}

// TestTerraformHonoursMultiAZ pins that generated Terraform follows the design
// instead of hardcoding a choice the tradeoffs contradict.
func TestTerraformHonoursMultiAZ(t *testing.T) {
	repos := testRepos(t)
	_, cat, designs := designsFor(t, repos, "aws")

	multiAZ := regexp.MustCompile(`multi_az\s*=\s*(true|false)`)

	for _, d := range designs {
		res, ok := resourceOf(d, "data.relational_postgres")
		if !ok {
			continue
		}

		hcl, err := tfgen.Generate(d, cat)
		if err != nil {
			t.Fatalf("design %s: %v", d.ID, err)
		}

		m := multiAZ.FindStringSubmatch(hcl)
		if m == nil {
			t.Errorf("design %s: generated terraform has no multi_az setting", d.ID)
			continue
		}
		if got, want := m[1] == "true", specBool(res, "multi_az"); got != want {
			t.Errorf("design %s (%s): terraform multi_az = %t, but the design spec says %t", d.ID, d.Name, got, want)
		}
	}
}

// TestPipelinePersists is the integration test: connect repositories through the
// real pipeline, read everything back, flip selection and phase, and confirm the
// projects list reflects it.
func TestPipelinePersists(t *testing.T) {
	iconMap, cat := load(t)

	st, err := store.Open(filepath.Join(t.TempDir(), "arch.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	project, err := st.UpsertProject("test")
	if err != nil {
		t.Fatalf("UpsertProject: %v", err)
	}
	if again, err := st.UpsertProject("test"); err != nil || again.ID != project.ID {
		t.Fatalf("UpsertProject is not idempotent: %v (%q vs %q)", err, again.ID, project.ID)
	}
	if project.Phase != model.PhaseDiscovery {
		t.Errorf("new project phase = %q, want %q", project.Phase, model.PhaseDiscovery)
	}

	for _, root := range testRoots() {
		if _, err := pipeline.Connect(st, project.ID, root); err != nil {
			t.Fatalf("Connect %s: %v", root, err)
		}
	}
	if _, err := pipeline.GenerateDesigns(context.Background(), st, cat, iconMap, project, "aws", "eu-west-1", pipeline.Options{}); err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	repos, err := st.ListRepositories(project.ID)
	if err != nil {
		t.Fatalf("ListRepositories: %v", err)
	}
	if len(repos) != 2 {
		t.Errorf("stored %d repositories, want 2", len(repos))
	}

	if _, ok, err := st.Requirements(project.ID); err != nil || !ok {
		t.Errorf("Requirements did not round-trip: ok=%t err=%v", ok, err)
	}

	designs, err := st.Designs(project.ID)
	if err != nil {
		t.Fatalf("Designs: %v", err)
	}
	if len(designs) != 3 {
		t.Fatalf("stored %d designs, want 3", len(designs))
	}
	for _, d := range designs {
		if d.Diagram == "" || d.Terraform == "" || d.Runbook == "" {
			t.Errorf("design %s is missing an artifact", d.Design.ID)
		}
		if d.Selected {
			t.Errorf("design %s is selected before any was chosen", d.Design.ID)
		}
	}

	if err := st.SelectDesign(project.ID, "B"); err != nil {
		t.Fatalf("SelectDesign: %v", err)
	}
	designs, _ = st.Designs(project.ID)
	for _, d := range designs {
		if want := d.Design.ID == "B"; d.Selected != want {
			t.Errorf("design %s selected = %t, want %t", d.Design.ID, d.Selected, want)
		}
	}

	if err := st.SetPhase(project.ID, model.PhaseImplementation); err != nil {
		t.Fatalf("SetPhase: %v", err)
	}
	updated, _, _ := st.Project(project.ID)
	if updated.Phase != model.PhaseImplementation {
		t.Errorf("phase = %q, want %q", updated.Phase, model.PhaseImplementation)
	}

	list, err := st.ListProjects()
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("ListProjects returned %d, want 1", len(list))
	}
	if list[0].SelectedCode != "B" || list[0].RepoCount != 2 || !list[0].HasRequirements {
		t.Errorf("summary = %+v, want selected B with 2 repos and requirements", list[0])
	}
}

// fakeReviewer stands in for the provider so the caching behaviour — the thing
// that controls token spend — can be tested without a network call. It implements
// both AI questions.
type fakeReviewer struct {
	reviewCalls int
	adviceCalls int
	reply       ai.Review
	advice      ai.RequirementAdvice
}

func (f *fakeReviewer) Name() string { return "fake-model" }

func (f *fakeReviewer) Review(context.Context, ai.Input) (ai.Review, ai.Usage, error) {
	f.reviewCalls++
	return f.reply, ai.Usage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15}, nil
}

func (f *fakeReviewer) AdviseRequirements(context.Context, ai.RequirementsInput) (ai.RequirementAdvice, ai.Usage, error) {
	f.adviceCalls++
	return f.advice, ai.Usage{PromptTokens: 20, CompletionTokens: 6, TotalTokens: 26}, nil
}

// TestAIStepsAreCachedAndApplied is the token-control contract for both
// questions: an unchanged input makes no call, an explicit re-run does, and the
// cached advice is applied to the requirement.
func TestAIStepsAreCachedAndApplied(t *testing.T) {
	iconMap, cat := load(t)

	st, err := store.Open(filepath.Join(t.TempDir(), "ai.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	project, err := st.UpsertProject("ai-test")
	if err != nil {
		t.Fatalf("UpsertProject: %v", err)
	}
	for _, root := range testRoots() {
		if _, err := pipeline.Connect(st, project.ID, root); err != nil {
			t.Fatalf("Connect: %v", err)
		}
	}
	if _, err := pipeline.GenerateDesigns(context.Background(), st, cat, iconMap, project, "aws", "eu-west-1", pipeline.Options{}); err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	fake := &fakeReviewer{
		reply:  ai.Review{RecommendedDesign: "B", Confidence: "medium", Rationale: "because"},
		advice: ai.RequirementAdvice{Workload: "worker", DataClass: "confidential", Availability: "99.99", Questions: []string{"What peak traffic?"}},
	}

	// --- design recommendation ---
	rec, outcome, err := pipeline.AssessDesigns(context.Background(), st, project, "aws", fake, false)
	if err != nil {
		t.Fatalf("AssessDesigns: %v", err)
	}
	if !outcome.Called || fake.reviewCalls != 1 {
		t.Fatalf("first assess: called=%t calls=%d, want true/1", outcome.Called, fake.reviewCalls)
	}
	if rec.RecommendedDesign != "B" {
		t.Errorf("recommended = %q, want B", rec.RecommendedDesign)
	}

	if _, outcome, err := pipeline.AssessDesigns(context.Background(), st, project, "aws", fake, false); err != nil || outcome.Called {
		t.Fatalf("second assess: called=%t err=%v, want a cache hit", outcome.Called, err)
	}
	if fake.reviewCalls != 1 {
		t.Errorf("unchanged recommendation input made %d calls, want 1", fake.reviewCalls)
	}
	if _, outcome, err := pipeline.AssessDesigns(context.Background(), st, project, "aws", fake, true); err != nil || !outcome.Called {
		t.Fatalf("forced assess: called=%t err=%v, want a real call", outcome.Called, err)
	}
	if fake.reviewCalls != 2 {
		t.Errorf("forced assess left calls=%d, want 2", fake.reviewCalls)
	}

	// --- requirements advice ---
	adv, outcome, err := pipeline.AdviseRequirements(context.Background(), st, project, "aws", fake, false)
	if err != nil {
		t.Fatalf("AdviseRequirements: %v", err)
	}
	if !outcome.Called || fake.adviceCalls != 1 {
		t.Fatalf("first advice: called=%t calls=%d, want true/1", outcome.Called, fake.adviceCalls)
	}
	if adv.Workload != "worker" || adv.Availability != "99.99" {
		t.Errorf("advice = %+v, want the fake's values", adv)
	}

	if _, outcome, err := pipeline.AdviseRequirements(context.Background(), st, project, "aws", fake, false); err != nil || outcome.Called {
		t.Fatalf("second advice: called=%t err=%v, want a cache hit", outcome.Called, err)
	}
	if fake.adviceCalls != 1 {
		t.Errorf("unchanged requirements input made %d calls, want 1", fake.adviceCalls)
	}

	// A refresh reuses the cached advice and applies it to the requirement, with
	// no further provider calls.
	if _, err := pipeline.GenerateDesigns(context.Background(), st, cat, iconMap, project, "aws", "eu-west-1", pipeline.Options{Reviewer: fake}); err != nil {
		t.Fatalf("Refresh with reviewer: %v", err)
	}
	if fake.adviceCalls != 1 || fake.reviewCalls != 2 {
		t.Errorf("refresh made calls: advice=%d review=%d, want 1/2", fake.adviceCalls, fake.reviewCalls)
	}

	req, ok, err := st.Requirements(project.ID)
	if err != nil || !ok {
		t.Fatalf("Requirements: ok=%t err=%v", ok, err)
	}
	if req.Workload != "worker" || req.DataClass != "confidential" || req.Availability != "99.99" {
		t.Errorf("requirement was not refined: %+v", req)
	}
	if len(req.OpenQuestions) != 1 || req.OpenQuestions[0] != "What peak traffic?" {
		t.Errorf("open questions = %v, want the model's question", req.OpenQuestions)
	}
}

// fakeAdvisor implements all three questions, so the pipeline can take the
// model-proposed-design path.
type fakeAdvisor struct {
	fakeReviewer
	designCalls int
	proposal    ai.DesignProposal
}

func (f *fakeAdvisor) ProposeDesigns(context.Context, ai.DesignsInput) (ai.DesignProposal, ai.Usage, error) {
	f.designCalls++
	return f.proposal, ai.Usage{PromptTokens: 30, CompletionTokens: 40, TotalTokens: 70}, nil
}

// TestProposeDesignsValidatedCachedAndUsed is the end-to-end contract for the
// design question: the model's proposal is validated into renderable designs,
// cached, and used by Refresh in place of the tier policy.
func TestProposeDesignsValidatedCachedAndUsed(t *testing.T) {
	iconMap, cat := load(t)

	st, err := store.Open(filepath.Join(t.TempDir(), "designs.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	project, err := st.UpsertProject("designs-test")
	if err != nil {
		t.Fatalf("UpsertProject: %v", err)
	}
	for _, root := range testRoots() {
		if _, err := pipeline.Connect(st, project.ID, root); err != nil {
			t.Fatalf("Connect: %v", err)
		}
	}
	if _, err := pipeline.GenerateDesigns(context.Background(), st, cat, iconMap, project, "aws", "eu-west-1", pipeline.Options{}); err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	advisor := &fakeAdvisor{proposal: ai.DesignProposal{
		Designs: []ai.ProposedDesign{
			{ID: "A", Name: "Small", Summary: "one box", Pros: []string{"cheapest"}, Cons: []string{"single zone"},
				Resources: []ai.ProposedResource{
					{Type: "compute.container_service", Label: "api"},
					{Type: "edge.load_balancer", Label: "lb"},
					{Type: "data.relational_postgres", Label: "db"},
					{Type: "compute.magic", Label: "bogus"}, // not a capability
				}},
			{ID: "B", Name: "Hardened", Summary: "ha", Resources: []ai.ProposedResource{
				{Type: "compute.kubernetes", Label: "cluster"},
				{Type: "platform.iam", Label: "iam"},
				{Type: "data.relational_postgres", Label: "db"},
			}},
		},
		RecommendedDesign: "B", Confidence: "high", Rationale: "matches the load",
	}}

	req, ok, err := st.Requirements(project.ID)
	if err != nil || !ok {
		t.Fatalf("Requirements: ok=%t err=%v", ok, err)
	}

	designs, outcome, err := pipeline.ProposeDesigns(context.Background(), st, cat, iconMap, project, "aws", req, advisor, catalog.SizeSmall, true, false)
	if err != nil {
		t.Fatalf("ProposeDesigns: %v", err)
	}
	if !outcome.Called || advisor.designCalls != 1 {
		t.Fatalf("first propose: called=%t calls=%d, want true/1", outcome.Called, advisor.designCalls)
	}
	if len(designs) != 2 || designs[0].ID != "A" || designs[1].ID != "B" {
		t.Fatalf("designs = %+v, want A and B", designs)
	}
	if len(designs[0].Resources) != 3 {
		t.Errorf("design A has %d resources, want the invented one dropped", len(designs[0].Resources))
	}
	if designs[0].Cost.TotalUSDMonth <= 0 {
		t.Error("cost should be computed from the catalog, not the model")
	}
	if len(designs[0].Connections) == 0 {
		t.Error("the model's design should still be wired into a topology")
	}

	// Unchanged input is served from the cache.
	if _, outcome, err := pipeline.ProposeDesigns(context.Background(), st, cat, iconMap, project, "aws", req, advisor, catalog.SizeSmall, true, false); err != nil || outcome.Called {
		t.Fatalf("second propose: called=%t err=%v, want a cache hit", outcome.Called, err)
	}
	if advisor.designCalls != 1 {
		t.Errorf("unchanged design input made %d calls, want 1", advisor.designCalls)
	}

	// Refresh now uses the model's designs instead of the tier policy.
	if _, err := pipeline.GenerateDesigns(context.Background(), st, cat, iconMap, project, "aws", "eu-west-1", pipeline.Options{Reviewer: advisor}); err != nil {
		t.Fatalf("Refresh with advisor: %v", err)
	}
	stored, err := st.Designs(project.ID)
	if err != nil {
		t.Fatalf("Designs: %v", err)
	}
	if len(stored) != 2 {
		t.Errorf("stored %d designs, want the model's 2 (tier policy has 3)", len(stored))
	}

	rec, _, ok, err := pipeline.Recommendation(st, project.ID)
	if err != nil || !ok {
		t.Fatalf("Recommendation: ok=%t err=%v", ok, err)
	}
	if rec.RecommendedDesign != "B" {
		t.Errorf("recommendation = %q, want B from the proposal", rec.RecommendedDesign)
	}
}

func hasType(d model.Design, resourceType string) bool {
	_, ok := resourceOf(d, resourceType)
	return ok
}

func resourceOf(d model.Design, resourceType string) (model.Resource, bool) {
	for _, r := range d.Resources {
		if r.Type == resourceType {
			return r, true
		}
	}
	return model.Resource{}, false
}

func specBool(r model.Resource, key string) bool {
	v, _ := r.Spec[key].(bool)
	return v
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
