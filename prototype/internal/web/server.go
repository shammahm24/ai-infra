// Package web renders the application: a projects list, and a project page that
// is a guided flow while a design is being chosen and a tabbed console once a
// design is built. It is server-rendered with html/template — no build step, no
// client framework — so the whole product runs from one Go binary.
package web

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/bredwood/architectureos-prototype/assets"
	"github.com/bredwood/architectureos-prototype/internal/ai"
	"github.com/bredwood/architectureos-prototype/internal/catalog"
	"github.com/bredwood/architectureos-prototype/internal/icons"
	"github.com/bredwood/architectureos-prototype/internal/model"
	"github.com/bredwood/architectureos-prototype/internal/pipeline"
	"github.com/bredwood/architectureos-prototype/internal/runbook"
	"github.com/bredwood/architectureos-prototype/internal/store"
)

// Config carries the settings the UI shows or needs to re-run the pipeline.
type Config struct {
	Provider    string
	Region      string
	ProfileName string
	ProfileRole string
	// Reviewer is the optional model. Nil means AI is off and no assessment is
	// offered in the UI.
	Reviewer ai.Reviewer
}

// Server holds everything the handlers need.
type Server struct {
	store *store.Store
	cat   *catalog.Catalog
	icons *icons.Map
	cfg   Config
	pages map[string]*template.Template
}

// New parses the templates and returns a ready server.
func New(st *store.Store, cat *catalog.Catalog, im *icons.Map, fsys fs.FS, cfg Config) (*Server, error) {
	if cfg.Provider == "" {
		cfg.Provider = "aws"
	}
	if cfg.Region == "" {
		cfg.Region = "eu-west-1"
	}
	if cfg.ProfileName == "" {
		cfg.ProfileName = "Engineering lead"
	}
	if cfg.ProfileRole == "" {
		cfg.ProfileRole = "local prototype"
	}

	pages, err := parsePages(fsys)
	if err != nil {
		return nil, err
	}
	return &Server{store: st, cat: cat, icons: im, cfg: cfg, pages: pages}, nil
}

// parsePages builds one template set per page, each including the shell and the
// shared partials. Separate sets avoid one page's "content" clobbering another's.
func parsePages(fsys fs.FS) (map[string]*template.Template, error) {
	funcs := template.FuncMap{
		"plural": func(n int, one, many string) string {
			if n == 1 {
				return one
			}
			return many
		},
	}

	out := map[string]*template.Template{}
	for _, page := range []string{"home", "project"} {
		t, err := template.New(page).Funcs(funcs).ParseFS(fsys,
			"templates/layout.html",
			"templates/partials.html",
			"templates/"+page+".html",
		)
		if err != nil {
			return nil, fmt.Errorf("parsing %s templates: %w", page, err)
		}
		out[page] = t
	}
	return out, nil
}

// plural is the Go-side twin of the template function, for prose built in Go.
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// Handler wires the routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("POST /projects", s.createProject)
	mux.HandleFunc("GET /projects/{id}", s.project)
	mux.HandleFunc("POST /projects/{id}/repositories", s.addRepository)
	mux.HandleFunc("POST /projects/{id}/design", s.selectDesign)
	mux.HandleFunc("POST /projects/{id}/build", s.build)
	mux.HandleFunc("POST /projects/{id}/ai", s.runAssessment)
	mux.HandleFunc("POST /projects/{id}/brief", s.saveBrief)
	mux.HandleFunc("POST /projects/{id}/steps", s.saveStep)
	mux.HandleFunc("POST /projects/{id}/answers", s.saveAnswers)
	mux.HandleFunc("POST /projects/{id}/iac", s.saveIaC)
	mux.HandleFunc("POST /projects/{id}/checklist", s.saveChecklist)
	mux.HandleFunc("POST /projects/{id}/delete", s.deleteProject)

	// Icons are served as separate documents. Inlining them would collide their
	// internal ids (gradients, clip paths) and mis-colour the diagram.
	sub, err := fs.Sub(assets.IconsFS, "icons")
	if err != nil {
		panic(err) // embedded at build time; a failure here is a programming error
	}
	mux.Handle("/icons/", http.StripPrefix("/icons/", http.FileServer(http.FS(sub))))

	return mux
}

// ---- view models -----------------------------------------------------------

// Signal is one status line: ok, a warning, or neutral information.
type Signal struct {
	Level string // ok | warn | info
	Text  string
}

// aiMeta is the provenance shown next to a model output.
type aiMeta struct {
	Model            string
	PromptTokens     int
	CompletionTokens int
}

type status struct {
	Label string
	Tone  string // ok | warn | info
}

type tab struct {
	Key   string
	Label string
}

// pageCommon is embedded by every page so the shell can render uniformly.
type pageCommon struct {
	Title       string
	NavProjects bool
	ProfileName string
	ProfileRole string
}

type homeProject struct {
	Project      model.Project
	RepoCount    int
	Status       status
	Signals      []Signal
	SelectedName string
}

type homeView struct {
	pageCommon
	Projects []homeProject
	Err      string
	Notice   string
}

// Steps 2 and 3 of the setup are confirmed explicitly, so neither is ticked off
// before the user has read the analysis and answered the questions.
const (
	StepAnalysis     = "analysis"
	StepRequirements = "requirements"
)

// designCard is a stored design plus the pieces a page needs to render it.
type designCard struct {
	Design    model.Design
	Selected  bool
	Diagram   template.HTML
	Terraform string
	Steps     []runbook.Step
	ProjectID string
	// ResourceJSON is the per-component detail behind this design's diagram, read
	// by the modal. Each design carries its own, so any diagram can be inspected.
	ResourceJSON string
}

// resourceRow is one component of the selected design, with the price and health
// the resources table shows.
type resourceRow struct {
	ID       string
	Label    string
	Type     string
	Service  string
	Provider string
	Stage    string
	Price    float64
	Status   string
}

// questionRow is one open question with whatever the user has answered so far.
type questionRow struct {
	Text   string
	Answer string
}

// deployStep is one runbook stage, shown as a checklist item as the user builds.
type deployStep struct {
	Order    int
	Title    string
	Purpose  string
	Commands []string
	Verify   []string
	Expect   string
	Rollback string
	Done     bool
}

type projectView struct {
	pageCommon

	Project          model.Project
	Discovery        bool
	Tab              string
	Tabs             []tab
	DesignTab        string
	DesignTabs       []tab
	DesignLinkPrefix string

	Repos           []model.Repository
	Requirements    model.Requirement
	HasRequirements bool
	Designs         []designCard
	SelectedDesign  *designCard
	Events          []store.Event
	Signals         []Signal
	IconIssues      []string

	AIAssessment  *model.AIRecommendation
	AIRecMeta     *aiMeta
	AIAdvice      *model.AIRequirementAdvice
	AIAdviceMeta  *aiMeta
	AIEnabled     bool
	AIRecommended string
	AIDesignError string

	ReposDone        bool
	AnalysisDone     bool
	RequirementsDone bool
	DesignDone       bool
	ChecklistDone    bool
	ReadyToBuild     bool

	DeploySteps       []deployStep
	ChecklistProgress string
	SizeLabel         string
	Ballpark          bool

	// The merged question list with the user's answers, and the selected design's
	// resources with prices and health.
	Questions     []questionRow
	Resources     []resourceRow
	ResourceTotal float64
	// ResourceJSON is the detail behind each diagram node, read by the modal.
	ResourceJSON string

	RepoPathPlaceholder string
	Err                 string
	Notice              string
}

// ---- handlers --------------------------------------------------------------

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListProjects()
	if err != nil {
		s.fail(w, err)
		return
	}

	view := homeView{
		pageCommon: pageCommon{
			Title:       "Projects",
			NavProjects: true,
			ProfileName: s.cfg.ProfileName,
			ProfileRole: s.cfg.ProfileRole,
		},
		Err:    r.URL.Query().Get("err"),
		Notice: r.URL.Query().Get("notice"),
	}
	for _, p := range list {
		st, sigs := projectStatus(p)
		view.Projects = append(view.Projects, homeProject{
			Project:      p.Project,
			RepoCount:    p.RepoCount,
			Status:       st,
			Signals:      sigs,
			SelectedName: p.SelectedName,
		})
	}

	s.render(w, "home", view)
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		redirect(w, r, "/?err="+url.QueryEscape("A project needs a name."))
		return
	}
	project, err := s.store.UpsertProject(name)
	if err != nil {
		redirect(w, r, "/?err="+url.QueryEscape(err.Error()))
		return
	}
	redirect(w, r, "/projects/"+project.ID)
}

func (s *Server) project(w http.ResponseWriter, r *http.Request) {
	project, ok, err := s.store.Project(r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}

	view, err := s.buildProjectView(project, r.URL.Query())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, "project", view)
}

func (s *Server) addRepository(w http.ResponseWriter, r *http.Request) {
	project, ok, err := s.store.Project(r.PathValue("id"))
	if err != nil || !ok {
		http.NotFound(w, r)
		return
	}

	path := strings.TrimSpace(r.FormValue("path"))
	if path == "" {
		s.redirectBack(w, r, project, "err", "Enter the path to a repository.")
		return
	}
	if _, err := pipeline.Connect(s.store, project.ID, path); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	// Connecting is free: it analyses the repository and derives requirements. The
	// design question waits until the user has said what they need.
	if _, err := pipeline.Prepare(r.Context(), s.store, project, s.cfg.Provider, s.cfg.Region,
		pipeline.Options{Reviewer: s.cfg.Reviewer}); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	s.redirectBack(w, r, project, "notice", "Repository connected.")
}

// saveBrief records the user's constraints and re-runs the pipeline, since the
// brief is part of the design question's input.
func (s *Server) saveBrief(w http.ResponseWriter, r *http.Request) {
	project, ok, err := s.store.Project(r.PathValue("id"))
	if err != nil || !ok {
		http.NotFound(w, r)
		return
	}

	budget := atoiClamp(r.FormValue("budget"), 0, 10_000_000)
	users := atoiClamp(r.FormValue("daily_active_users"), 0, 1_000_000_000)
	if err := s.store.SetProjectBrief(project.ID, budget, users); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	project.BudgetUSDMonth, project.DailyActiveUsers = budget, users

	// Saving the brief is what asks for designs: the footprint and the budget are
	// part of the design question's input, and this is the explicit action.
	if _, err := pipeline.GenerateDesigns(r.Context(), s.store, s.cat, s.icons, project, s.cfg.Provider, s.cfg.Region,
		pipeline.Options{Reviewer: s.cfg.Reviewer}); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	s.redirectBack(w, r, project, "notice", "Brief saved.")
}

// saveChecklist stores which deploy steps the user has completed.
func (s *Server) saveChecklist(w http.ResponseWriter, r *http.Request) {
	project, ok, err := s.store.Project(r.PathValue("id"))
	if err != nil || !ok {
		http.NotFound(w, r)
		return
	}

	stored, err := s.store.Designs(project.ID)
	if err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	code := selectedCode(stored)
	if code == "" {
		s.redirectBack(w, r, project, "err", "Select a design before using the checklist.")
		return
	}

	orders := make([]int, 0, 8)
	if err := r.ParseForm(); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	for _, v := range r.Form["done"] {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			orders = append(orders, n)
		}
	}
	if err := s.store.SaveChecklist(project.ID, code, orders); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	s.redirectBack(w, r, project, "notice", "Checklist saved.")
}

// saveStep confirms a setup step the user has reviewed.
func (s *Server) saveStep(w http.ResponseWriter, r *http.Request) {
	project, ok, err := s.store.Project(r.PathValue("id"))
	if err != nil || !ok {
		http.NotFound(w, r)
		return
	}

	step := strings.TrimSpace(r.FormValue("step"))
	if step != StepAnalysis && step != StepRequirements {
		s.redirectBack(w, r, project, "err", "Unknown step.")
		return
	}
	if err := s.store.SetStepDone(project.ID, step, true); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	s.redirectBack(w, r, project, "notice", "Step marked done.")
}

// saveAnswers stores the replies to the open questions and folds them back into the
// pipeline, since the model is told what the user said.
func (s *Server) saveAnswers(w http.ResponseWriter, r *http.Request) {
	project, ok, err := s.store.Project(r.PathValue("id"))
	if err != nil || !ok {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}

	questions := r.Form["question"]
	replies := r.Form["answer"]
	answers := make(map[string]string, len(questions))
	for i, q := range questions {
		if i < len(replies) {
			answers[q] = replies[i]
		}
	}
	if err := s.store.SaveAnswers(project.ID, answers); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	// Answering the questions is what completes the requirements step.
	if err := s.store.SetStepDone(project.ID, StepRequirements, true); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}

	// Requirements always benefit from the answers. Designs are refreshed only when
	// they already exist, so answering before the brief does not jump the gate.
	opts := pipeline.Options{Reviewer: s.cfg.Reviewer}
	if _, err := pipeline.Prepare(r.Context(), s.store, project, s.cfg.Provider, s.cfg.Region, opts); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	stored, err := s.store.Designs(project.ID)
	if err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	if len(stored) > 0 {
		if _, err := pipeline.GenerateDesigns(r.Context(), s.store, s.cat, s.icons, project, s.cfg.Provider, s.cfg.Region, opts); err != nil {
			s.redirectBack(w, r, project, "err", err.Error())
			return
		}
	}
	s.redirectBack(w, r, project, "notice", "Answers saved.")
}

// saveIaC stores an edited IaC file against the selected design.
func (s *Server) saveIaC(w http.ResponseWriter, r *http.Request) {
	project, ok, err := s.store.Project(r.PathValue("id"))
	if err != nil || !ok {
		http.NotFound(w, r)
		return
	}

	stored, err := s.store.Designs(project.ID)
	if err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	code := selectedCode(stored)
	if code == "" {
		s.redirectBack(w, r, project, "err", "Select a design before editing its IaC.")
		return
	}

	body := r.FormValue("iac")
	if strings.TrimSpace(body) == "" {
		s.redirectBack(w, r, project, "err", "The infra code cannot be empty.")
		return
	}

	before := ""
	for _, d := range stored {
		if d.Design.ID == code {
			before = d.Terraform
		}
	}

	if err := s.store.SaveDesignArtifact(project.ID, code, model.ArtifactTerraform, body); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}

	// A change to the code invalidates the deploy work: the steps have to be run
	// again against what will actually be applied. An unchanged save keeps them.
	if strings.TrimSpace(body) != strings.TrimSpace(before) {
		if err := s.store.ResetChecklist(project.ID, code); err != nil {
			s.redirectBack(w, r, project, "err", err.Error())
			return
		}
		if err := s.store.AppendEvent(project.ID, "iac-changed",
			"design "+code+" infra code changed; deploy steps reset"); err != nil {
			s.redirectBack(w, r, project, "err", err.Error())
			return
		}
		s.redirectBack(w, r, project, "notice", "Infra code saved. The deploy steps were reset.")
		return
	}

	s.redirectBack(w, r, project, "notice", "Infra code saved.")
}

// deleteProject removes a project, but only when the user typed the word.
func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	project, ok, err := s.store.Project(r.PathValue("id"))
	if err != nil || !ok {
		http.NotFound(w, r)
		return
	}

	if strings.TrimSpace(r.FormValue("confirm")) != "delete" {
		s.redirectBack(w, r, project, "err", `Type "delete" to confirm.`)
		return
	}
	if err := s.store.DeleteProject(project.ID); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	redirect(w, r, "/?notice="+url.QueryEscape("Project "+project.Name+" deleted."))
}

// runAssessment forces a fresh model assessment, ignoring the cache. It is the
// only way a project is sent to the provider twice with the same evidence.
func (s *Server) runAssessment(w http.ResponseWriter, r *http.Request) {
	project, ok, err := s.store.Project(r.PathValue("id"))
	if err != nil || !ok {
		http.NotFound(w, r)
		return
	}

	if s.cfg.Reviewer == nil {
		s.redirectBack(w, r, project, "err", "AI assessment is off. Set AI_ENABLED=true and AI_API_KEY to use it.")
		return
	}

	// A re-run forces every question and recomputes the designs, so a change to
	// the model is applied everywhere at once.
	if _, err := pipeline.GenerateDesigns(r.Context(), s.store, s.cat, s.icons, project, s.cfg.Provider, s.cfg.Region,
		pipeline.Options{Reviewer: s.cfg.Reviewer, ForceAI: true}); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}

	var parts []string
	if _, outcome, ok, _ := pipeline.RequirementAdvice(s.store, project.ID); ok {
		parts = append(parts, fmt.Sprintf("requirements %d + %d tokens", outcome.PromptTokens, outcome.CompletionTokens))
	}
	if _, outcome, ok, _ := pipeline.Recommendation(s.store, project.ID); ok {
		parts = append(parts, fmt.Sprintf("recommendation %d + %d tokens", outcome.PromptTokens, outcome.CompletionTokens))
	}

	if len(parts) == 0 {
		s.redirectBack(w, r, project, "notice", "Nothing to assess yet — connect a repository first.")
		return
	}
	s.redirectBack(w, r, project, "notice", "Assessment updated ("+strings.Join(parts, ", ")+").")
}

func (s *Server) selectDesign(w http.ResponseWriter, r *http.Request) {
	project, ok, err := s.store.Project(r.PathValue("id"))
	if err != nil || !ok {
		http.NotFound(w, r)
		return
	}

	code := strings.TrimSpace(r.FormValue("code"))
	if code == "" {
		s.redirectBack(w, r, project, "err", "No design was given.")
		return
	}
	if err := s.store.SelectDesign(project.ID, code); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	if err := s.store.AppendEvent(project.ID, "design-selected", "design "+code+" selected"); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	s.redirectBack(w, r, project, "notice", "Design "+code+" selected.")
}

func (s *Server) build(w http.ResponseWriter, r *http.Request) {
	project, ok, err := s.store.Project(r.PathValue("id"))
	if err != nil || !ok {
		http.NotFound(w, r)
		return
	}

	stored, err := s.store.Designs(project.ID)
	if err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	code := selectedCode(stored)
	if code == "" {
		s.redirectBack(w, r, project, "err", "Select a design before building.")
		return
	}

	// Building is the last step: the deploy checklist has to be complete, so
	// "live" means the infrastructure was actually stood up.
	var selected *store.DesignArtifact
	for i := range stored {
		if stored[i].Selected {
			selected = &stored[i]
			break
		}
	}
	steps := runbook.Build(selected.Design, s.cat).Steps
	done, err := s.store.Checklist(project.ID, code)
	if err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	completed := 0
	for _, step := range steps {
		if done[step.Order] {
			completed++
		}
	}
	if len(steps) > 0 && completed < len(steps) {
		s.redirectBack(w, r, project, "err",
			fmt.Sprintf("Finish the deploy checklist first — %d of %d steps done.", completed, len(steps)))
		return
	}

	if err := s.store.SetPhase(project.ID, model.PhaseImplementation); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	if err := s.store.AppendEvent(project.ID, "building", "implementation started"); err != nil {
		s.redirectBack(w, r, project, "err", err.Error())
		return
	}
	redirect(w, r, "/projects/"+project.ID+"?tab=monitoring")
}

// ---- view assembly ---------------------------------------------------------

func (s *Server) buildProjectView(project model.Project, q url.Values) (projectView, error) {
	repos, err := s.store.ListRepositories(project.ID)
	if err != nil {
		return projectView{}, err
	}
	req, hasReq, err := s.store.Requirements(project.ID)
	if err != nil {
		return projectView{}, err
	}
	stored, err := s.store.Designs(project.ID)
	if err != nil {
		return projectView{}, err
	}
	events, err := s.store.Events(project.ID, 20)
	if err != nil {
		return projectView{}, err
	}

	recommendation, recOutcome, hasRec, err := pipeline.Recommendation(s.store, project.ID)
	if err != nil {
		return projectView{}, err
	}
	advice, adviceOutcome, hasAdvice, err := pipeline.RequirementAdvice(s.store, project.ID)
	if err != nil {
		return projectView{}, err
	}

	view := projectView{
		pageCommon: pageCommon{
			Title:       project.Name,
			NavProjects: true,
			ProfileName: s.cfg.ProfileName,
			ProfileRole: s.cfg.ProfileRole,
		},
		Project:             project,
		Discovery:           project.Phase != model.PhaseImplementation,
		Repos:               repos,
		Requirements:        req,
		HasRequirements:     hasReq,
		Events:              events,
		AIEnabled:           s.cfg.Reviewer != nil,
		RepoPathPlaceholder: "/path/to/checkout",
	}
	if hasRec {
		view.AIAssessment = &recommendation
		view.AIRecommended = recommendation.RecommendedDesign
		view.AIRecMeta = &aiMeta{Model: recOutcome.Model, PromptTokens: recOutcome.PromptTokens, CompletionTokens: recOutcome.CompletionTokens}
	}
	if hasAdvice {
		view.AIAdvice = &advice
		view.AIAdviceMeta = &aiMeta{Model: adviceOutcome.Model, PromptTokens: adviceOutcome.PromptTokens, CompletionTokens: adviceOutcome.CompletionTokens}
	}

	for _, d := range stored {
		_, _, details := s.resourceDetails(d.Design)
		card := designCard{
			Design:       d.Design,
			Selected:     d.Selected,
			Diagram:      template.HTML(d.Diagram),
			Terraform:    d.Terraform,
			Steps:        runbook.Build(d.Design, s.cat).Steps,
			ProjectID:    project.ID,
			ResourceJSON: details,
		}
		view.Designs = append(view.Designs, card)
		view.DesignTabs = append(view.DesignTabs, tab{
			Key:   d.Design.ID,
			Label: "Design " + d.Design.ID + " · " + d.Design.Name,
		})
		if d.Selected {
			selected := card
			view.SelectedDesign = &selected
		}
	}

	analysisDone, err := s.store.StepDone(project.ID, StepAnalysis)
	if err != nil {
		return projectView{}, err
	}
	requirementsDone, err := s.store.StepDone(project.ID, StepRequirements)
	if err != nil {
		return projectView{}, err
	}

	view.ReposDone = len(repos) > 0
	view.AnalysisDone = analysisDone
	view.RequirementsDone = requirementsDone
	view.DesignDone = view.SelectedDesign != nil

	// The deploy checklist belongs to the selected design, so switching design
	// starts a fresh one.
	if view.SelectedDesign != nil {
		done, err := s.store.Checklist(project.ID, view.SelectedDesign.Design.ID)
		if err != nil {
			return projectView{}, err
		}

		selectedSteps := view.SelectedDesign.Steps
		completed := 0
		for _, step := range selectedSteps {
			checked := done[step.Order]
			if checked {
				completed++
			}
			view.DeploySteps = append(view.DeploySteps, deployStep{
				Order:    step.Order,
				Title:    step.Title,
				Purpose:  step.Purpose,
				Commands: step.Commands,
				Verify:   step.Verify,
				Expect:   step.Expect,
				Rollback: step.Rollback,
				Done:     checked,
			})
		}
		view.ChecklistDone = len(selectedSteps) > 0 && completed == len(selectedSteps)
		view.ChecklistProgress = fmt.Sprintf("%d of %d steps done", completed, len(selectedSteps))
		view.SizeLabel = view.SelectedDesign.Design.Size
	}

	for _, d := range stored {
		if d.Design.Cost.Ballpark {
			view.Ballpark = true
		}
	}

	// Questions: the model's plus the derived ones, de-duplicated, each with whatever
	// the user has answered. Answers feed back into the next design question, so a
	// question is defined once here no matter which stage raised it.
	answers, err := s.store.Answers(project.ID)
	if err != nil {
		return projectView{}, err
	}
	var questionTexts []string
	if view.AIAdvice != nil {
		questionTexts = append(questionTexts, view.AIAdvice.Questions...)
	}
	questionTexts = append(questionTexts, req.OpenQuestions...)
	if view.AIAssessment != nil {
		questionTexts = append(questionTexts, view.AIAssessment.Questions...)
	}
	view.Questions = mergeQuestions(questionTexts, answers)

	// The selected design's components, with price and health, for monitoring.
	if view.SelectedDesign != nil {
		rows, total, details := s.resourceDetails(view.SelectedDesign.Design)
		view.Resources = rows
		view.ResourceTotal = total
		view.ResourceJSON = details
	}

	view.ReadyToBuild = view.ReposDone && view.DesignDone && view.ChecklistDone

	if view.Discovery {
		view.DesignLinkPrefix = "/projects/" + project.ID + "?d="
	} else {
		view.DesignLinkPrefix = "/projects/" + project.ID + "?tab=designs&d="
	}

	view.DesignTab = q.Get("d")
	if !hasTab(view.DesignTabs, view.DesignTab) {
		view.DesignTab = defaultDesignTab(view)
	}

	if !view.Discovery {
		view.Tabs = []tab{
			{Key: "monitoring", Label: "Monitoring"},
			{Key: "iac", Label: "Infra code"},
			{Key: "repositories", Label: "Repositories"},
			{Key: "analysis", Label: "Analysis & requirements"},
			{Key: "designs", Label: "Designs"},
		}
		view.Tab = q.Get("tab")
		if !hasTab(view.Tabs, view.Tab) {
			view.Tab = "monitoring"
		}
	}

	view.Signals = monitoringSignals(view)
	view.AIDesignError = latestDesignError(events)
	view.Err = q.Get("err")
	view.Notice = q.Get("notice")

	return view, nil
}

// projectStatus summarises a project for the list, and lists the signals worth
// surfacing at a glance.
func projectStatus(p model.ProjectSummary) (status, []Signal) {
	var sigs []Signal

	if p.RepoCount == 0 {
		sigs = append(sigs, Signal{"warn", "No repositories connected"})
	} else {
		sigs = append(sigs, Signal{"info", fmt.Sprintf("%d %s analysed", p.RepoCount, plural(p.RepoCount, "repository", "repositories"))})
	}

	if p.SelectedCode == "" {
		sigs = append(sigs, Signal{"warn", "No design selected"})
	} else {
		sigs = append(sigs, Signal{"ok", fmt.Sprintf("Design %s selected", p.SelectedCode)})
	}

	st := status{Label: "Designing", Tone: "info"}
	if p.Project.Phase == model.PhaseImplementation {
		st = status{Label: "Live", Tone: "ok"}
	} else if p.RepoCount == 0 {
		st = status{Label: "Empty", Tone: "warn"}
	}
	return st, sigs
}

// monitoringSignals is what the Monitoring tab reports. Until real telemetry is
// wired in, it is honest about what it knows: the health posture the selected
// design implies, plus the state of the project itself.
func monitoringSignals(v projectView) []Signal {
	var sigs []Signal

	if v.SelectedDesign == nil {
		return append(sigs, Signal{"warn", "No design selected — nothing to monitor yet"})
	}

	d := v.SelectedDesign.Design
	sigs = append(sigs, Signal{"ok", fmt.Sprintf("Design %s (%s) is the active architecture", d.ID, d.Name)})
	sigs = append(sigs, Signal{"info", fmt.Sprintf("%d resources across %s", len(d.Resources), d.Region)})

	// Component health, so working/faulty reads here as well as on each component
	// of the diagram.
	var faulty, working []string
	for _, r := range v.Resources {
		switch r.Status {
		case "error":
			faulty = append(faulty, r.Label)
		case "ok":
			working = append(working, r.Label)
		}
	}
	switch {
	case len(faulty) > 0:
		sigs = append(sigs, Signal{"error", fmt.Sprintf("%d faulty: %s", len(faulty), strings.Join(faulty, ", "))})
		if len(working) > 0 {
			sigs = append(sigs, Signal{"ok", fmt.Sprintf("%d %s working", len(working), plural(len(working), "component", "components"))})
		}
	case len(working) > 0:
		sigs = append(sigs, Signal{"ok", fmt.Sprintf("All %d %s working", len(working), plural(len(working), "component", "components"))})
	}

	for _, pro := range d.Pros {
		sigs = append(sigs, Signal{"ok", pro})
	}
	for _, con := range d.Cons {
		sigs = append(sigs, Signal{"warn", con})
	}

	if len(v.Repos) == 0 {
		sigs = append(sigs, Signal{"warn", "No repositories connected"})
	} else {
		sigs = append(sigs, Signal{"info", fmt.Sprintf("Watching %d %s for changes", len(v.Repos), plural(len(v.Repos), "repository", "repositories"))})
	}

	return sigs
}

// ---- helpers ---------------------------------------------------------------

func (s *Server) render(w http.ResponseWriter, page string, data any) {
	t, ok := s.pages[page]
	if !ok {
		http.Error(w, "unknown page", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.ExecuteTemplate(w, "layout", data); err != nil {
		// Headers are already sent by the time execution can fail, so this only logs.
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

// redirectBack returns to a project, preserving the phase-appropriate section so
// a message lands where the user was.
func (s *Server) redirectBack(w http.ResponseWriter, r *http.Request, project model.Project, key, msg string) {
	target := "/projects/" + project.ID
	if project.Phase == model.PhaseImplementation {
		q := url.Values{}
		if tab := r.URL.Query().Get("tab"); tab != "" {
			q.Set("tab", tab)
		}
		if d := r.URL.Query().Get("d"); d != "" {
			q.Set("d", d)
		}
		q.Set(key, msg)
		target += "?" + q.Encode()
	} else {
		target += "?" + url.Values{key: {msg}}.Encode()
	}
	redirect(w, r, target)
}

func redirect(w http.ResponseWriter, r *http.Request, target string) {
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func selectedCode(designs []store.DesignArtifact) string {
	for _, d := range designs {
		if d.Selected {
			return d.Design.ID
		}
	}
	return ""
}

// resourceDetails resolves a design's resources into the table rows, the monthly
// total, and the JSON the diagram modal reads. It serves the monitoring table (the
// selected design) and every design's diagram, so any of them can be inspected.
func (s *Server) resourceDetails(d model.Design) ([]resourceRow, float64, string) {
	prices := make(map[string]float64, len(d.Cost.Lines))
	for _, line := range d.Cost.Lines {
		prices[line.Label] = line.Amount
	}

	rows := make([]resourceRow, 0, len(d.Resources))
	for _, r := range d.Resources {
		provider := r.Provider
		if provider == "" {
			provider = d.Provider
		}
		row := resourceRow{
			ID:      r.ID,
			Label:   model.ResourceLabel(r),
			Type:    r.Type,
			Service: r.Type,
			Stage:   s.cat.Stage(r.Type),
			Price:   prices[model.ResourceLabel(r)],
			Status:  r.Status,
		}
		if svc, ok := s.cat.Service(r.Type); ok && svc.Label != "" {
			row.Service = svc.Label
		}
		if res, err := s.icons.Resolve(r.Type, provider); err == nil {
			row.Provider = res.ProviderName
		}
		rows = append(rows, row)
	}

	details := make(map[string]map[string]any, len(rows))
	for _, r := range rows {
		details[r.ID] = map[string]any{
			"label": r.Label, "service": r.Service, "provider": r.Provider,
			"stage": r.Stage, "price": r.Price, "status": r.Status, "type": r.Type,
		}
	}
	encoded := "{}"
	if b, err := json.Marshal(details); err == nil {
		encoded = string(b)
	}
	return rows, d.Cost.TotalUSDMonth, encoded
}

// defaultDesignTab decides which design's panel opens first: the model's pick when
// there is one, otherwise the selected design, otherwise the first option.
func defaultDesignTab(v projectView) string {
	if hasTab(v.DesignTabs, v.AIRecommended) {
		return v.AIRecommended
	}
	if v.SelectedDesign != nil {
		return v.SelectedDesign.Design.ID
	}
	if len(v.DesignTabs) > 0 {
		return v.DesignTabs[0].Key
	}
	return ""
}

func hasTab(tabs []tab, key string) bool {
	for _, t := range tabs {
		if t.Key == key {
			return true
		}
	}
	return false
}

// mergeQuestions de-duplicates the question list and attaches the user's answers.
// The model's questions and the derived ones overlap, so this is where the single
// list is formed.
func mergeQuestions(texts []string, answers map[string]string) []questionRow {
	seen := map[string]bool{}
	out := make([]questionRow, 0, len(texts))
	for _, q := range texts {
		q = strings.TrimSpace(q)
		if q == "" || seen[q] {
			continue
		}
		seen[q] = true
		out = append(out, questionRow{Text: q, Answer: answers[q]})
	}
	return out
}

// latestDesignError returns the most recent design failure, unless a later run
// succeeded. Events arrive newest first.
func latestDesignError(events []store.Event) string {
	for _, e := range events {
		switch e.Kind {
		case "design-error":
			return e.Detail
		case "proposed", "designed":
			return ""
		}
	}
	return ""
}

func atoiClamp(s string, min, max int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < min {
		return min
	}
	if n > max {
		return max
	}
	return n
}
