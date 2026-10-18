package web

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/bredwood/architectureos-prototype/internal/ai"
	"github.com/bredwood/architectureos-prototype/internal/catalog"
	"github.com/bredwood/architectureos-prototype/internal/icons"
	"github.com/bredwood/architectureos-prototype/internal/model"
	"github.com/bredwood/architectureos-prototype/internal/store"
)

// newTestServer builds a server over a fresh database. Templates are read from
// the source tree rather than the embedded FS, which main owns.
func newTestServer(t *testing.T) (*Server, *store.Store, model.Project) {
	t.Helper()
	return newTestServerWith(t, Config{Provider: "aws", Region: "eu-west-1"})
}

func newTestServerWith(t *testing.T, cfg Config) (*Server, *store.Store, model.Project) {
	t.Helper()

	iconMap, err := icons.Load()
	if err != nil {
		t.Fatalf("icons.Load: %v", err)
	}
	cat, err := catalog.Load(iconMap)
	if err != nil {
		t.Fatalf("catalog.Load: %v", err)
	}

	st, err := store.Open(filepath.Join(t.TempDir(), "web.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	srv, err := New(st, cat, iconMap, os.DirFS("../.."), cfg)
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}

	project, err := st.UpsertProject("acme")
	if err != nil {
		t.Fatalf("UpsertProject: %v", err)
	}
	return srv, st, project
}

// stubReviewer stands in for the provider so the AI path can be exercised
// without a network call. It answers both questions.
type stubReviewer struct {
	calls       int
	adviceCalls int
}

func (s *stubReviewer) Name() string { return "stub-model" }

func (s *stubReviewer) Review(context.Context, ai.Input) (ai.Review, ai.Usage, error) {
	s.calls++
	return ai.Review{
		RecommendedDesign: "A",
		Confidence:        "high",
		Rationale:         "The cheapest option still separates compute from data.",
		Questions:         []string{"What peak traffic do you expect?"},
		Risks:             []string{"a single zone is a single point of failure"},
	}, ai.Usage{PromptTokens: 11, CompletionTokens: 7, TotalTokens: 18}, nil
}

func (s *stubReviewer) AdviseRequirements(context.Context, ai.RequirementsInput) (ai.RequirementAdvice, ai.Usage, error) {
	s.adviceCalls++
	return ai.RequirementAdvice{
		Workload:     "http_api",
		DataClass:    "confidential",
		Availability: "99.9",
		Notes:        "A single API with Postgres and a cache implies a stateful request path.",
		Questions:    []string{"Does the checkout path store card data?"},
	}, ai.Usage{PromptTokens: 21, CompletionTokens: 6, TotalTokens: 27}, nil
}

// completeChecklist ticks every deploy step. The step count depends on the
// design, so a generous range is submitted; only real steps count.
func completeChecklist(t *testing.T, h http.Handler, projectID string) {
	t.Helper()
	form := url.Values{}
	for i := 1; i <= 12; i++ {
		form.Add("done", strconv.Itoa(i))
	}
	post(t, h, "/projects/"+projectID+"/checklist", form)
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func post(t *testing.T, h http.Handler, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func body(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	b, err := io.ReadAll(rec.Result().Body)
	if err != nil {
		t.Fatalf("reading body: %v", err)
	}
	return string(b)
}

// TestHomeListsProjectsAndSignals covers the landing page: a project with no
// repositories shows up with the signal that says so.
func TestHomeListsProjectsAndSignals(t *testing.T) {
	srv, _, _ := newTestServer(t)
	rec := get(t, srv.Handler(), "/")

	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	page := body(t, rec)
	for _, want := range []string{"Projects", "acme", "No repositories connected", "No design selected", "Create project"} {
		if !strings.Contains(page, want) {
			t.Errorf("home page is missing %q", want)
		}
	}
}

// TestCreateProject covers the create form and its redirect.
func TestCreateProject(t *testing.T) {
	srv, _, _ := newTestServer(t)
	rec := post(t, srv.Handler(), "/projects", url.Values{"name": {"payments"}})

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /projects = %d, want 303", rec.Code)
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, "/projects/") {
		t.Fatalf("redirect to %q, want a project path", loc)
	}

	page := body(t, get(t, srv.Handler(), loc))
	if !strings.Contains(page, "Designing") || !strings.Contains(page, "Connect repositories") {
		t.Error("a new project should open in the discovery stepper")
	}
	if !strings.Contains(page, "Build infrastructure") {
		t.Error("the discovery view should offer a build button")
	}
	if strings.Contains(page, "Monitoring") {
		t.Error("tabs should not appear before a design is built")
	}
}

// TestAddRepositoryThenChooseThenBuild walks the whole golden path through the
// handlers: connect a repository, select a design, build, and land on monitoring.
func TestAddRepositoryThenChooseThenBuild(t *testing.T) {
	srv, _, project := newTestServer(t)
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	rec := post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("connect repository = %d (%s), want 303", rec.Code, body(t, rec))
	}

	// Designing is an explicit step now, so the brief has to be saved first.
	if rec := post(t, h, "/projects/"+project.ID+"/brief", url.Values{"daily_active_users": {"5000"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("save brief = %d, want 303", rec.Code)
	}

	page := body(t, get(t, h, "/projects/"+project.ID))
	for _, want := range []string{"checkout-api", "Recommendations", "Design A", "Lean"} {
		if !strings.Contains(page, want) {
			t.Errorf("after connecting a repository, page is missing %q", want)
		}
	}

	// Build must be refused while no design is selected.
	if rec := post(t, h, "/projects/"+project.ID+"/build", nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("build with no design = %d, want 303 (rejection redirect)", rec.Code)
	}

	// Select a design.
	if rec := post(t, h, "/projects/"+project.ID+"/design", url.Values{"code": {"A"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("select design = %d, want 303", rec.Code)
	}
	page = body(t, get(t, h, "/projects/"+project.ID))
	if !strings.Contains(page, "Selected") {
		t.Error("the chosen design should be marked as selected")
	}

	// The deploy checklist is what unlocks the build.
	completeChecklist(t, h, project.ID)

	// Build.
	rec = post(t, h, "/projects/"+project.ID+"/build", nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/projects/"+project.ID+"?tab=monitoring" {
		t.Fatalf("build = %d to %q, want 303 to monitoring", rec.Code, rec.Header().Get("Location"))
	}

	page = body(t, get(t, h, "/projects/"+project.ID))
	for _, want := range []string{"Live", "Monitoring", "Repositories", "Analysis &amp; requirements", "Designs"} {
		if !strings.Contains(page, want) {
			t.Errorf("live project is missing %q", want)
		}
	}
	if !strings.Contains(page, "active architecture") {
		t.Error("monitoring should report the active design")
	}
}

// TestProjectTabsAndDesignSubtabs checks tab routing once a project is live.
func TestProjectTabsAndDesignSubtabs(t *testing.T) {
	srv, _, project := newTestServer(t)
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	post(t, h, "/projects/"+project.ID+"/brief", url.Values{"daily_active_users": {"5000"}})
	post(t, h, "/projects/"+project.ID+"/design", url.Values{"code": {"B"}})
	completeChecklist(t, h, project.ID)
	post(t, h, "/projects/"+project.ID+"/build", nil)

	designs := body(t, get(t, h, "/projects/"+project.ID+"?tab=designs&d=A"))
	for _, want := range []string{"Design A", "Architecture", "Cost", "Tradeoffs"} {
		if !strings.Contains(designs, want) {
			t.Errorf("designs tab (design A) is missing %q", want)
		}
	}

	analysis := body(t, get(t, h, "/projects/"+project.ID+"?tab=analysis"))
	for _, want := range []string{"Components", "Questions", "Workload"} {
		if !strings.Contains(analysis, want) {
			t.Errorf("analysis tab is missing %q", want)
		}
	}
}

// TestAIAssessmentFlow drives the AI path through the handlers with a stub
// reviewer: the recommendation and its reasoning appear, and a re-run is offered.
func TestAIAssessmentFlow(t *testing.T) {
	reviewer := &stubReviewer{}
	srv, _, project := newTestServerWith(t, Config{Provider: "aws", Region: "eu-west-1", Reviewer: reviewer})
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	post(t, h, "/projects/"+project.ID+"/brief", url.Values{"daily_active_users": {"5000"}})

	if rec := post(t, h, "/projects/"+project.ID+"/ai", nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /ai = %d, want 303", rec.Code)
	}

	page := body(t, get(t, h, "/projects/"+project.ID))
	for _, want := range []string{
		"AI assessment", "Recommends design A", "high confidence",
		"stub-model", "11 in + 7 out tokens",
		"What peak traffic do you expect?", "single point of failure",
		"AI reading of the evidence", "Does the checkout path store card data?",
		"21 in + 6 out tokens",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("AI assessment page is missing %q", want)
		}
	}
	if reviewer.calls == 0 {
		t.Error("the reviewer was never called")
	}
	if reviewer.adviceCalls == 0 {
		t.Error("the requirements advisor was never called")
	}
}

// stubProposer implements all three questions and can be made to fail, so the
// "AI is production" behaviour — model designs only, no built-in fallback — can be
// tested without a network call.
type stubProposer struct {
	failing bool
	calls   int
}

func (s *stubProposer) Name() string { return "stub-proposer" }

func (s *stubProposer) Review(context.Context, ai.Input) (ai.Review, ai.Usage, error) {
	return ai.Review{}, ai.Usage{}, nil
}

func (s *stubProposer) AdviseRequirements(context.Context, ai.RequirementsInput) (ai.RequirementAdvice, ai.Usage, error) {
	return ai.RequirementAdvice{}, ai.Usage{}, nil
}

func (s *stubProposer) ProposeDesigns(context.Context, ai.DesignsInput) (ai.DesignProposal, ai.Usage, error) {
	s.calls++
	if s.failing {
		return ai.DesignProposal{}, ai.Usage{}, errors.New("provider unavailable")
	}
	return ai.DesignProposal{
		Designs: []ai.ProposedDesign{
			{ID: "A", Name: "Custom Single", Summary: "one service",
				Resources: []ai.ProposedResource{
					{Type: "compute.container_service", Label: "api"},
					{Type: "edge.load_balancer", Label: "lb"},
				}},
			{ID: "B", Name: "Custom Cluster", Summary: "kubernetes",
				Resources: []ai.ProposedResource{
					{Type: "compute.kubernetes", Label: "cluster"},
					{Type: "edge.load_balancer", Label: "lb"},
				}},
		},
		RecommendedDesign: "B", Confidence: "high", Rationale: "fits the evidence",
	}, ai.Usage{PromptTokens: 50, CompletionTokens: 30, TotalTokens: 80}, nil
}

// TestAIDesignsReplaceTiersAndFailuresDoNotFallBack is the production contract:
// with AI on, the designs are the model's, and a failure leaves nothing built-in
// in their place.
func TestAIDesignsReplaceTiersAndFailuresDoNotFallBack(t *testing.T) {
	reviewer := &stubProposer{}
	srv, st, project := newTestServerWith(t, Config{Provider: "aws", Region: "eu-west-1", Reviewer: reviewer})
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	post(t, h, "/projects/"+project.ID+"/brief", url.Values{"daily_active_users": {"5000"}})

	page := body(t, get(t, h, "/projects/"+project.ID))
	for _, want := range []string{"Custom Single", "Custom Cluster", "Recommends design B"} {
		if !strings.Contains(page, want) {
			t.Errorf("AI designs are missing %q", want)
		}
	}
	for _, unwanted := range []string{"Lean", "Balanced", "Resilient"} {
		if strings.Contains(page, unwanted) {
			t.Errorf("with AI on, the built-in design %q should not appear", unwanted)
		}
	}
	if designs, _ := st.Designs(project.ID); len(designs) != 2 {
		t.Errorf("stored %d designs, want the model's 2", len(designs))
	}

	// Now make the model fail: nothing built-in may take its place.
	reviewer.failing = true
	post(t, h, "/projects/"+project.ID+"/ai", nil)

	page = body(t, get(t, h, "/projects/"+project.ID))
	if !strings.Contains(page, "Designs could not be generated") {
		t.Error("a design failure should be surfaced, not hidden")
	}
	if strings.Contains(page, "Lean") || strings.Contains(page, "Balanced") {
		t.Error("a failure must not fall back to the built-in tier policy")
	}
	if designs, _ := st.Designs(project.ID); len(designs) != 0 {
		t.Errorf("stored %d designs after a failure, want none", len(designs))
	}
}

// TestBriefIsSavedAndRefreshesDesigns pins that the user's constraints are stored
// and that changing them re-runs the design question.
func TestBriefIsSavedAndRefreshesDesigns(t *testing.T) {
	reviewer := &stubProposer{}
	srv, st, project := newTestServerWith(t, Config{Provider: "aws", Region: "eu-west-1", Reviewer: reviewer})
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	post(t, h, "/projects/"+project.ID+"/brief", url.Values{"daily_active_users": {"5000"}})
	before := reviewer.calls

	rec := post(t, h, "/projects/"+project.ID+"/brief", url.Values{"budget": {"1200"}, "daily_active_users": {"25000"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save brief = %d, want 303", rec.Code)
	}

	got, _, err := st.Project(project.ID)
	if err != nil {
		t.Fatalf("Project: %v", err)
	}
	if got.BudgetUSDMonth != 1200 || got.DailyActiveUsers != 25000 {
		t.Errorf("brief = %d/%d, want 1200/25000", got.BudgetUSDMonth, got.DailyActiveUsers)
	}
	if reviewer.calls <= before {
		t.Error("changing the brief should re-run the design question")
	}
}

// TestDeleteProjectRequiresConfirmation pins that deletion needs the typed word,
// and that it takes the project's children with it.
func TestDeleteProjectRequiresConfirmation(t *testing.T) {
	srv, st, project := newTestServer(t)
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	post(t, h, "/projects/"+project.ID+"/brief", url.Values{"daily_active_users": {"5000"}})

	if rec := post(t, h, "/projects/"+project.ID+"/delete", url.Values{"confirm": {"nope"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("delete with the wrong word = %d, want 303", rec.Code)
	}
	if _, ok, _ := st.Project(project.ID); !ok {
		t.Fatal("the project was deleted without the confirmation word")
	}

	rec := post(t, h, "/projects/"+project.ID+"/delete", url.Values{"confirm": {"delete"}})
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/?") {
		t.Fatalf("delete = %d to %q, want 303 to the projects list", rec.Code, rec.Header().Get("Location"))
	}
	if _, ok, _ := st.Project(project.ID); ok {
		t.Error("the project still exists after deletion")
	}
	if repos, err := st.ListRepositories(project.ID); err != nil || len(repos) != 0 {
		t.Errorf("child repositories were not removed: %d, err=%v", len(repos), err)
	}
}

// TestBuildIsGatedOnTheDeployChecklist pins that a selected design is not enough:
// every deploy step has to be ticked before the project goes live.
func TestBuildIsGatedOnTheDeployChecklist(t *testing.T) {
	srv, _, project := newTestServer(t)
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	post(t, h, "/projects/"+project.ID+"/brief", url.Values{"daily_active_users": {"5000"}})
	post(t, h, "/projects/"+project.ID+"/design", url.Values{"code": {"A"}})

	// Refused: the project stays in discovery.
	post(t, h, "/projects/"+project.ID+"/build", nil)

	page := body(t, get(t, h, "/projects/"+project.ID))
	if !strings.Contains(page, "Tick every deploy step") {
		t.Error("the build bar should say why it is disabled")
	}
	if !strings.Contains(page, `name="done"`) {
		t.Error("the deploy checklist should render checkboxes")
	}

	completeChecklist(t, h, project.ID)
	rec := post(t, h, "/projects/"+project.ID+"/build", nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/projects/"+project.ID+"?tab=monitoring" {
		t.Fatalf("build after the checklist = %d to %q, want 303 to monitoring", rec.Code, rec.Header().Get("Location"))
	}

	live := body(t, get(t, h, "/projects/"+project.ID+"?tab=iac"))
	if !strings.Contains(live, "required_version") {
		t.Error("the IaC tab should show the generated code")
	}
}

// TestBallparkWhenTheBriefIsEmpty pins the unknown case: designs are still
// produced, priced at the smallest footprint, and marked as a ballpark.
func TestBallparkWhenTheBriefIsEmpty(t *testing.T) {
	srv, st, project := newTestServer(t)
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	post(t, h, "/projects/"+project.ID+"/brief", url.Values{})

	designs, err := st.Designs(project.ID)
	if err != nil || len(designs) == 0 {
		t.Fatalf("designs: %d err=%v, want some", len(designs), err)
	}
	for _, d := range designs {
		if d.Design.Size != "small" {
			t.Errorf("design %s size = %q, want small", d.Design.ID, d.Design.Size)
		}
		if !d.Design.Cost.Ballpark {
			t.Errorf("design %s should be marked a ballpark", d.Design.ID)
		}
	}

	page := body(t, get(t, h, "/projects/"+project.ID))
	for _, want := range []string{"set daily active users", "Your constraints"} {
		if !strings.Contains(page, want) {
			t.Errorf("page is missing %q", want)
		}
	}
}

// TestSizedFromTheBrief pins the known case: daily active users choose the footprint.
func TestSizedFromTheBrief(t *testing.T) {
	srv, st, project := newTestServer(t)
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	post(t, h, "/projects/"+project.ID+"/brief", url.Values{"daily_active_users": {"25000"}})

	designs, err := st.Designs(project.ID)
	if err != nil || len(designs) == 0 {
		t.Fatalf("designs: %d err=%v", len(designs), err)
	}
	for _, d := range designs {
		if d.Design.Size != "medium" || d.Design.Cost.Ballpark {
			t.Errorf("design %s: size=%q ballpark=%t, want medium/false", d.Design.ID, d.Design.Size, d.Design.Cost.Ballpark)
		}
	}
}

// TestUnknownProjectIs404 pins that a bad id does not panic or 500.
func TestUnknownProjectIs404(t *testing.T) {
	srv, _, _ := newTestServer(t)
	if rec := get(t, srv.Handler(), "/projects/nope"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /projects/nope = %d, want 404", rec.Code)
	}
}

// capturingProposer records the design question's input so a test can assert what
// the model was actually told.
type capturingProposer struct {
	stubProposer
	last ai.DesignsInput
}

func (c *capturingProposer) ProposeDesigns(ctx context.Context, in ai.DesignsInput) (ai.DesignProposal, ai.Usage, error) {
	c.last = in
	return c.stubProposer.ProposeDesigns(ctx, in)
}

// TestDiscoveryStepsAreConfirmedOneAtATime pins the gating the user asked for:
// connecting a repository ticks only that step, and the analysis and requirements
// steps each need their own explicit action.
func TestDiscoveryStepsAreConfirmedOneAtATime(t *testing.T) {
	srv, st, project := newTestServer(t)
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})

	page := body(t, get(t, h, "/projects/"+project.ID))
	if !strings.Contains(page, "Looks right") {
		t.Error("the analysis step should offer an explicit confirmation")
	}
	if !strings.Contains(page, `name="answer"`) {
		t.Error("the requirements step should render a text box per question")
	}

	if done, _ := st.StepDone(project.ID, StepAnalysis); done {
		t.Error("the analysis step should not be ticked before it is confirmed")
	}
	if done, _ := st.StepDone(project.ID, StepRequirements); done {
		t.Error("the requirements step should not be ticked before it is answered")
	}

	post(t, h, "/projects/"+project.ID+"/steps", url.Values{"step": {StepAnalysis}})
	if done, _ := st.StepDone(project.ID, StepAnalysis); !done {
		t.Error("confirming the analysis should tick it")
	}
	if done, _ := st.StepDone(project.ID, StepRequirements); done {
		t.Error("confirming the analysis must not tick the requirements step")
	}
}

// TestAnswersAreStoredAndSentToTheModel pins that answers round-trip through the
// store and become part of the design question's input.
func TestAnswersAreStoredAndSentToTheModel(t *testing.T) {
	proposer := &capturingProposer{}
	srv, st, project := newTestServerWith(t, Config{Provider: "aws", Region: "eu-west-1", Reviewer: proposer})
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	// Designs have to exist before an answer can flow back into them, so the brief
	// (which asks for designs) comes first.
	post(t, h, "/projects/"+project.ID+"/brief", url.Values{"daily_active_users": {"5000"}})

	const q, a = "What peak traffic do you expect?", "about 200 rps at peak"
	if rec := post(t, h, "/projects/"+project.ID+"/answers", url.Values{"question": {q}, "answer": {a}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("save answers = %d, want 303", rec.Code)
	}

	stored, err := st.Answers(project.ID)
	if err != nil {
		t.Fatalf("Answers: %v", err)
	}
	if stored[q] != a {
		t.Errorf("stored answer = %q, want %q", stored[q], a)
	}
	if done, _ := st.StepDone(project.ID, StepRequirements); !done {
		t.Error("saving answers should complete the requirements step")
	}

	var found bool
	for _, ans := range proposer.last.Context.Answers {
		if ans.Question == q && ans.Answer == a {
			found = true
		}
	}
	if !found {
		t.Errorf("model input answers = %+v, want the saved reply", proposer.last.Context.Answers)
	}
}

// TestIaCEditIsPersisted pins request: the generated IaC is editable, and the
// edited body is what is stored and shown from then on.
func TestIaCEditIsPersisted(t *testing.T) {
	srv, st, project := newTestServer(t)
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	post(t, h, "/projects/"+project.ID+"/brief", url.Values{"daily_active_users": {"5000"}})
	post(t, h, "/projects/"+project.ID+"/design", url.Values{"code": {"A"}})

	const edited = "# edited by the user\nresource \"x\" \"y\" {}\n"
	if rec := post(t, h, "/projects/"+project.ID+"/iac", url.Values{"iac": {edited}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("save IaC = %d, want 303", rec.Code)
	}

	artifacts, err := st.Designs(project.ID)
	if err != nil {
		t.Fatalf("Designs: %v", err)
	}
	for _, d := range artifacts {
		if d.Design.ID == "A" {
			if d.Terraform != edited {
				t.Errorf("stored IaC = %q, want the edited body", d.Terraform)
			}
			return
		}
	}
	t.Fatal("design A not found")
}

// TestMonitoringShowsResourcePricesAndTotal pins request: the resources table
// carries a price per resource and a total.
func TestMonitoringShowsResourcePricesAndTotal(t *testing.T) {
	srv, _, project := newTestServer(t)
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	post(t, h, "/projects/"+project.ID+"/brief", url.Values{"daily_active_users": {"5000"}})
	post(t, h, "/projects/"+project.ID+"/design", url.Values{"code": {"A"}})
	completeChecklist(t, h, project.ID)
	post(t, h, "/projects/"+project.ID+"/build", nil)

	page := body(t, get(t, h, "/projects/"+project.ID+"?tab=monitoring"))
	if !strings.Contains(page, "Resources") {
		t.Fatal("monitoring should list the resources")
	}
	if !strings.Contains(page, `<td class="num">$`) {
		t.Error("each resource row should carry a price")
	}
	if !strings.Contains(page, "<strong>Total</strong>") {
		t.Error("the resource table should total the prices")
	}
	if !strings.Contains(page, "data-resources") {
		t.Error("the diagram should carry the detail the modal reads")
	}
}

// TestDesignsOpenOnADesign pins the regression where the default sub-tab matched
// no design and the recommendation panel came up empty.
func TestDesignsOpenOnADesign(t *testing.T) {
	srv, _, project := newTestServer(t)
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	post(t, h, "/projects/"+project.ID+"/brief", url.Values{"daily_active_users": {"5000"}})

	page := body(t, get(t, h, "/projects/"+project.ID))
	for _, want := range []string{"Recommendations", "Architecture", "Cost", "Tradeoffs"} {
		if !strings.Contains(page, want) {
			t.Errorf("with designs generated, the default view should show %q", want)
		}
	}
	if designs := strings.Count(page, "data-design-panel="); designs > 0 {
		if got, want := strings.Count(page, `class="rec-block"`), designs*3; got != want {
			t.Errorf("got %d recommendation blocks for %d designs, want %d", got, designs, want)
		}
		// Only the top of the recommendation collapses; it starts open.
		if got, want := strings.Count(page, `class="panel rec-panel" open`), designs; got != want {
			t.Errorf("got %d closeable recommendation blocks, want %d", got, want)
		}
		// The design picker is a vertical list, one item per design.
		if got := strings.Count(page, `class="design-nav-item`); got != designs {
			t.Errorf("got %d design nav items for %d designs", got, designs)
		}
	} else {
		t.Error("the recommendation panels should be rendered")
	}
	if strings.Contains(page, `class="rec-section"`) {
		t.Error("the sections below the top should stay open, not collapse")
	}
}

// TestMergeQuestionsDeDuplicates pins that the model's questions and the derived
// ones form one list, trimmed and de-duplicated.
func TestMergeQuestionsDeDuplicates(t *testing.T) {
	got := mergeQuestions([]string{"A?", " B? ", "A?", ""}, map[string]string{"A?": "yes"})
	if len(got) != 2 {
		t.Fatalf("merged %d questions, want 2: %+v", len(got), got)
	}
	if got[0].Text != "A?" || got[0].Answer != "yes" {
		t.Errorf("first = %+v, want A? with its answer", got[0])
	}
	if got[1].Text != "B?" {
		t.Errorf("second = %+v, want the trimmed B?", got[1])
	}
}

// buildLive walks the golden path so a project is in the implementation phase.
func buildLive(t *testing.T, srv *Server, st *store.Store, project model.Project) http.Handler {
	t.Helper()
	h := srv.Handler()
	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	post(t, h, "/projects/"+project.ID+"/brief", url.Values{"daily_active_users": {"5000"}})
	post(t, h, "/projects/"+project.ID+"/design", url.Values{"code": {"A"}})
	completeChecklist(t, h, project.ID)
	post(t, h, "/projects/"+project.ID+"/build", nil)
	return h
}

// TestDesignPanelsRenderForInPlaceSwitching pins request: the design sub-tabs
// switch without a reload, so every design's panel is in the document and only
// the active one is shown.
func TestDesignPanelsRenderForInPlaceSwitching(t *testing.T) {
	srv, st, project := newTestServer(t)
	h := buildLive(t, srv, st, project)

	page := body(t, get(t, h, "/projects/"+project.ID+"?tab=designs&d=B"))
	if n := strings.Count(page, "data-design-panel="); n != 3 {
		t.Errorf("rendered %d design panels, want 3 in the document", n)
	}
	if !strings.Contains(page, `data-design-tab="A"`) || !strings.Contains(page, `data-design-tab="C"`) {
		t.Error("every design should have a sub-tab")
	}
	if !strings.Contains(page, `data-design-panel="A" hidden`) {
		t.Error("a design that is not active should be hidden, not omitted")
	}
}

// TestDiagramModalAndHealthOnEveryTab pins requests 1 and 2: a diagram is
// inspectable on any tab, and the health signal sits on each component.
func TestDiagramModalAndHealthOnEveryTab(t *testing.T) {
	srv, st, project := newTestServer(t)
	h := buildLive(t, srv, st, project)

	for _, tab := range []string{"monitoring", "designs"} {
		page := body(t, get(t, h, "/projects/"+project.ID+"?tab="+tab))
		if !strings.Contains(page, `id="modal"`) {
			t.Errorf("%s: the detail modal should be on the page", tab)
		}
		if !strings.Contains(page, `data-resources="`) {
			t.Errorf("%s: a diagram should carry its component detail", tab)
		}
		if strings.Contains(page, `<td class="num">$`) == false && tab == "monitoring" {
			t.Error("monitoring should show prices")
		}
	}

	// The health signal is labelled on each component, not only listed elsewhere.
	mon := body(t, get(t, h, "/projects/"+project.ID+"?tab=monitoring"))
	nodes := strings.Count(mon, `class="node"`)
	if nodes == 0 {
		t.Fatal("no diagram nodes rendered")
	}
	if got := strings.Count(mon, "● healthy"); got != nodes {
		t.Errorf("got %d labelled health signals for %d nodes, want one per component", got, nodes)
	}
	if strings.Contains(mon, "<circle") {
		t.Error("the corner dot should be gone; health is labelled on the component")
	}
	// The resources rows open the same detail, so the table is inspectable too.
	if got := strings.Count(mon, `<tr data-resource="`); got != nodes {
		t.Errorf("got %d clickable resource rows for %d nodes", got, nodes)
	}
}

// TestSignalsReportComponentHealth pins that working/faulty components appear in
// the signals list, not only on the diagram.
func TestSignalsReportComponentHealth(t *testing.T) {
	srv, st, project := newTestServer(t)
	h := buildLive(t, srv, st, project)

	page := body(t, get(t, h, "/projects/"+project.ID+"?tab=monitoring"))
	if !strings.Contains(page, "components working") {
		t.Error("the signals list should report the working components")
	}
}

// TestAIAssessmentIsCloseable pins that the AI assessment on the designs tab is a
// closeable panel, like the recommendation it sits beside.
func TestAIAssessmentIsCloseable(t *testing.T) {
	reviewer := &stubReviewer{}
	srv, _, project := newTestServerWith(t, Config{Provider: "aws", Region: "eu-west-1", Reviewer: reviewer})
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	post(t, h, "/projects/"+project.ID+"/brief", url.Values{"daily_active_users": {"5000"}})

	page := body(t, get(t, h, "/projects/"+project.ID))
	if !strings.Contains(page, `<span class="rec-name">AI assessment</span>`) {
		t.Error("the AI assessment should render as a closeable panel")
	}
}

// TestIaCEditResetsTheChecklist pins request 3: ticks reflect the last
// implementation, an unchanged save keeps them, and a change clears them.
func TestIaCEditResetsTheChecklist(t *testing.T) {
	srv, st, project := newTestServer(t)
	h := srv.Handler()

	repoPath := filepath.Join("..", "..", "testdata", "checkout-api")
	post(t, h, "/projects/"+project.ID+"/repositories", url.Values{"path": {repoPath}})
	post(t, h, "/projects/"+project.ID+"/brief", url.Values{"daily_active_users": {"5000"}})
	post(t, h, "/projects/"+project.ID+"/design", url.Values{"code": {"A"}})
	completeChecklist(t, h, project.ID)

	if done, _ := st.Checklist(project.ID, "A"); len(done) == 0 {
		t.Fatal("the checklist should be saved from the last run")
	}

	stored, err := st.Designs(project.ID)
	if err != nil {
		t.Fatalf("Designs: %v", err)
	}
	current := ""
	for _, d := range stored {
		if d.Design.ID == "A" {
			current = d.Terraform
		}
	}

	// Saving the same code keeps the ticks.
	post(t, h, "/projects/"+project.ID+"/iac", url.Values{"iac": {current}})
	if done, _ := st.Checklist(project.ID, "A"); len(done) == 0 {
		t.Error("an unchanged save should keep the deploy ticks")
	}

	// Changing the code resets them.
	post(t, h, "/projects/"+project.ID+"/iac", url.Values{"iac": {current + "\n# changed by the user\n"}})
	if done, _ := st.Checklist(project.ID, "A"); len(done) != 0 {
		t.Errorf("a code change should reset the deploy ticks, got %v", done)
	}
}

// TestInfraCodeIsLabelledAndReadOnlyByDefault pins request 3: the tab reads
// "Infra code" and the code is a view until Edit is pressed.
func TestInfraCodeIsLabelledAndReadOnlyByDefault(t *testing.T) {
	srv, st, project := newTestServer(t)
	h := buildLive(t, srv, st, project)

	page := body(t, get(t, h, "/projects/"+project.ID+"?tab=iac"))
	for _, want := range []string{"Infra code", "data-code-edit", "data-code-view", "data-code-input", "required_version"} {
		if !strings.Contains(page, want) {
			t.Errorf("the infra code tab is missing %q", want)
		}
	}
	if strings.Contains(page, "Terraform tab") {
		t.Error("the old Terraform label should be gone")
	}
}
