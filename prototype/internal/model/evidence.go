package model

import "time"

// Evidence is what deterministic analysis found in one repository. It is
// produced without any model involvement, which makes it reproducible, free and
// testable — and it is the only thing that ever leaves the machine, never source
// files.
type Evidence struct {
	Repo        string    `json:"repo"`
	Root        string    `json:"root"`
	Languages   []string  `json:"languages"`
	Manifests   []string  `json:"manifests"`
	Services    []Service `json:"services"`
	Datastores  []string  `json:"datastores"`
	Messaging   []string  `json:"messaging"`
	ThirdParty  []string  `json:"third_party"`
	ConfigKeys  []string  `json:"config_keys"`
	ExistingIaC []string  `json:"existing_iac"`
	Signals     []string  `json:"signals"` // why each conclusion was drawn
	ScannedAt   time.Time `json:"scanned_at"`
}

// Service is a deployable unit found in the repository.
type Service struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"` // http_api | worker | static_site
	Port    int    `json:"port,omitempty"`
	Repo    string `json:"repo"`
	Runtime string `json:"runtime,omitempty"`
}

// Requirement is what the application needs, derived from evidence rather than
// asked of the user. Every entry carries its Basis, so a conclusion can always
// be traced back to the signal that produced it.
type Requirement struct {
	App           string      `json:"app"`
	Provider      string      `json:"provider"`
	Workload      string      `json:"workload"`
	PeakRPS       int         `json:"peak_rps"`
	DataClass     string      `json:"data_class"`
	Availability  string      `json:"availability"`
	Regions       []string    `json:"regions"`
	Components    []Component `json:"components"`
	OpenQuestions []string    `json:"open_questions"`
	Basis         []string    `json:"basis"` // which signal produced which conclusion
}

// Component is one deployable unit that the design must accommodate.
type Component struct {
	Name     string `json:"name"`
	Repo     string `json:"repo"`
	Kind     string `json:"kind"`
	Stateful bool   `json:"stateful"`
}

// Project is the central entity: repositories, evidence, requirements, designs
// and artifacts all hang off it.
type Project struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Phase     string    `json:"phase"`
	CreatedAt time.Time `json:"created_at"`

	// The brief is what the code cannot tell us. It is asked of the user and
	// passed to the model, which is why changing it re-runs the design question.
	//
	// BudgetUSDMonth is a ceiling; DailyActiveUsers drives bandwidth and storage
	// sizing, so it is asked for explicitly rather than inferred.
	BudgetUSDMonth   int `json:"budget_usd_month"`
	DailyActiveUsers int `json:"daily_active_users"`
}

// Project phases. A project spends its first life in discovery, gathering
// repositories and choosing a design, then moves to implementation once a design
// is built and there is something to monitor.
const (
	PhaseDiscovery      = "discovery"
	PhaseImplementation = "implementation"
)

// ProjectSummary is the row the projects list needs: the project plus enough
// derived state to show its status without loading every child record.
type ProjectSummary struct {
	Project         Project
	RepoCount       int
	HasRequirements bool
	SelectedCode    string
	SelectedName    string
}

// Repository is one connected repository belonging to a project.
type Repository struct {
	ID         string    `json:"id"`
	ProjectID  string    `json:"project_id"`
	Name       string    `json:"name"`
	Source     string    `json:"source"`
	AnalysedAt time.Time `json:"analysed_at,omitempty"`
	Evidence   Evidence  `json:"evidence"`
}

// ArtifactKind names a generated artifact.
type ArtifactKind string

const (
	ArtifactTerraform ArtifactKind = "terraform"
	ArtifactDiagram   ArtifactKind = "diagram"
	ArtifactRunbook   ArtifactKind = "runbook"
)

// AIRecommendation is the model's choice among the synthesised designs.
type AIRecommendation struct {
	RecommendedDesign string   `json:"recommended_design"`
	Confidence        string   `json:"confidence"`
	Rationale         string   `json:"rationale"`
	Questions         []string `json:"questions"`
	Risks             []string `json:"risks"`
	Notes             string   `json:"notes"`
}

// AIRequirementAdvice is the model's refinement of the requirements, derived
// from evidence alone — before any design exists. Values are validated against
// fixed sets before they are applied, so a bad answer cannot warp the design.
type AIRequirementAdvice struct {
	Workload     string   `json:"workload"`
	PeakRPS      int      `json:"peak_rps"`
	DataClass    string   `json:"data_class"`
	Availability string   `json:"availability"`
	Questions    []string `json:"questions"`
	Notes        string   `json:"notes"`
}

// AIDesignNote is the stored result of the design question: the validated
// designs the model proposed, plus the recommendation it came with. Storing the
// designs makes the note self-contained, so a cache hit returns exactly what was
// proposed rather than whatever happens to be in the designs table.
type AIDesignNote struct {
	Designs           []Design `json:"designs"`
	RecommendedDesign string   `json:"recommended_design"`
	Confidence        string   `json:"confidence"`
	Rationale         string   `json:"rationale"`
	Risks             []string `json:"risks"`
	Questions         []string `json:"questions"`
	Notes             string   `json:"notes"`
}

// The questions the model is asked. They are cached under separate kinds, so each
// keeps its own input hash.
const (
	AIKindRecommendation = "recommendation"
	AIKindRequirements   = "requirements"
	// AIKindDesigns is the model's own design proposal, which carries its
	// recommendation too. When present it supersedes AIKindRecommendation.
	AIKindDesigns = "designs"
)
