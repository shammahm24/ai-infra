// Package ai adds a model's judgement where the rules run out.
//
// It is deliberately narrow. The model does not write Terraform, draw diagrams or
// invent resources — it picks one of the designs the pipeline has already
// synthesised and explains itself. Everything it returns is prose or a choice
// among known options, so a poor answer degrades the advice instead of producing
// something that cannot be rendered.
//
// It is gated (AI_ENABLED) and bounded: one request per change, a capped input, a
// capped output, a timeout, and a result cached by a hash of the input, so
// re-rendering the same project costs nothing.
package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/bredwood/architectureos-prototype/internal/model"
)

// Reviewer is the seam between the pipeline and whatever provides judgement. A
// nil Reviewer means AI is off and the deterministic output stands alone.
type Reviewer interface {
	Review(ctx context.Context, in Input) (Review, Usage, error)
	// Name identifies the model in stored notes and logs.
	Name() string
}

// RequirementsAdvisor is the optional first question, asked from evidence alone
// before any design exists. A Reviewer that also implements it gets asked to
// refine the requirements; one that does not is simply not asked.
type RequirementsAdvisor interface {
	AdviseRequirements(ctx context.Context, in RequirementsInput) (RequirementAdvice, Usage, error)
	Name() string
}

// Review is the model's assessment of the synthesised designs.
type Review struct {
	RecommendedDesign string   `json:"recommended_design"`
	Confidence        string   `json:"confidence"`
	Rationale         string   `json:"rationale"`
	Questions         []string `json:"questions"`
	Risks             []string `json:"risks"`
	Notes             string   `json:"notes"`
}

// Usage is the token accounting the provider returns.
type Usage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// RequirementAdvice is the model's refinement of the requirements. Every field
// is optional: a value outside the allowed set is dropped and the deterministic
// default stands.
type RequirementAdvice struct {
	Workload     string   `json:"workload"`
	PeakRPS      int      `json:"peak_rps"`
	DataClass    string   `json:"data_class"`
	Availability string   `json:"availability"`
	Questions    []string `json:"questions"`
	Notes        string   `json:"notes"`
}

// DesignProposal is the model's own set of candidate designs plus its pick. The
// designs are constrained to the capability types it was given; the pipeline
// validates them again before anything is rendered.
type DesignProposal struct {
	Designs           []ProposedDesign `json:"designs"`
	RecommendedDesign string           `json:"recommended_design"`
	Confidence        string           `json:"confidence"`
	Rationale         string           `json:"rationale"`
	Risks             []string         `json:"risks"`
	Questions         []string         `json:"questions"`
	Notes             string           `json:"notes"`
}

// ProposedDesign is one candidate, expressed in capability types.
type ProposedDesign struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Summary     string             `json:"summary"`
	Resources   []ProposedResource `json:"resources"`
	Pros        []string           `json:"pros"`
	Cons        []string           `json:"cons"`
	Assumptions []string           `json:"assumptions"`
}

// ProposedResource names a capability and the label to show for it.
type ProposedResource struct {
	Type  string `json:"type"`
	Label string `json:"label"`
}

// Caps on what is sent. They keep a large monorepo from turning into a large bill.
const (
	maxListItems          = 12
	maxResources          = 40
	maxInputChars         = 16000
	maxRationale          = 1500
	maxQuestionLen        = 300
	maxItemsOut           = 8
	maxDesigns            = 3
	maxResourcesPerDesign = 24
)

// Input is the compressed picture of the application the model is asked about.
// Only this leaves the machine — never source files.
type Input struct {
	App          string        `json:"app"`
	Provider     string        `json:"provider"`
	Repositories []RepoInput   `json:"repositories"`
	Designs      []DesignInput `json:"designs"`
	Context      Context       `json:"context"`
}

// RepoInput is one repository's evidence, reduced to what decides a design.
type RepoInput struct {
	Name           string   `json:"name"`
	Languages      []string `json:"languages,omitempty"`
	Services       []string `json:"services,omitempty"`
	Datastores     []string `json:"datastores,omitempty"`
	Messaging      []string `json:"messaging,omitempty"`
	ThirdParty     []string `json:"third_party,omitempty"`
	ConfigKeyCount int      `json:"config_key_count"`
	ExistingIaC    []string `json:"existing_iac,omitempty"`
}

// DesignInput is one candidate design, reduced to its shape and tradeoff.
type DesignInput struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Summary      string   `json:"summary"`
	CostUSDMonth float64  `json:"cost_usd_month"`
	Resources    []string `json:"resources"`
	Pros         []string `json:"pros,omitempty"`
	Cons         []string `json:"cons,omitempty"`
}

// Brief is what the code cannot tell us and the user supplies. It is optional:
// zero values mean "unknown", and the model is told nothing rather than a guess.
// DailyActiveUsers drives bandwidth and storage sizing, so it is asked for
// directly instead of being inferred.
type Brief struct {
	BudgetUSDMonth   int `json:"budget_usd_month,omitempty"`
	DailyActiveUsers int `json:"daily_active_users,omitempty"`
}

// Answer is the user's reply to one of the platform's questions. Answers are sent
// with every question, because what the user says changes what is recommended.
type Answer struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// Context is everything the user supplied: the brief and their answers.
type Context struct {
	Brief   Brief    `json:"brief"`
	Answers []Answer `json:"answers,omitempty"`
}

// RequirementsInput is the evidence alone, asked before any design exists.
type RequirementsInput struct {
	App          string      `json:"app"`
	Provider     string      `json:"provider"`
	Repositories []RepoInput `json:"repositories"`
	Context      Context     `json:"context"`
}

// DesignsInput is everything needed to propose designs: the evidence, the derived
// requirements, the user's brief and answers, and the exact set of capability
// types the platform can render.
type DesignsInput struct {
	App          string            `json:"app"`
	Provider     string            `json:"provider"`
	Repositories []RepoInput       `json:"repositories"`
	Requirements RequirementsBrief `json:"requirements"`
	Context      Context           `json:"context"`
	Capabilities []CapabilityInput `json:"capabilities"`
}

// RequirementsBrief is the derived requirement, reduced to what shapes a design.
type RequirementsBrief struct {
	Workload     string `json:"workload"`
	PeakRPS      int    `json:"peak_rps,omitempty"`
	DataClass    string `json:"data_class"`
	Availability string `json:"availability"`
}

// CapabilityInput is one renderable capability: the type to use and how it reads.
type CapabilityInput struct {
	Type  string `json:"type"`
	Label string `json:"label"`
	Layer string `json:"layer"`
}

// BuildInput compresses a project into the smallest input that still supports a
// real recommendation.
func BuildInput(app, provider string, repos []model.Repository, designs []model.Design, ctx Context) Input {
	in := Input{App: app, Provider: provider, Repositories: buildRepoInputs(repos), Context: ctx}

	for _, d := range designs {
		types := make([]string, 0, len(d.Resources))
		for _, res := range d.Resources {
			types = append(types, res.Type)
		}
		in.Designs = append(in.Designs, DesignInput{
			ID:           d.ID,
			Name:         d.Name,
			Summary:      d.Summary,
			CostUSDMonth: d.Cost.TotalUSDMonth,
			Resources:    capList(types, maxResources),
			Pros:         capList(d.Pros, maxListItems),
			Cons:         capList(d.Cons, maxListItems),
		})
	}

	return in
}

// BuildRequirementsInput compresses a project to the evidence the requirements
// question needs, plus whatever the user told us.
func BuildRequirementsInput(app, provider string, repos []model.Repository, ctx Context) RequirementsInput {
	return RequirementsInput{App: app, Provider: provider, Repositories: buildRepoInputs(repos), Context: ctx}
}

// BuildDesignsInput compresses a project for the design question: evidence,
// requirements, what the user told us, and the closed vocabulary of capability
// types the model may use.
func BuildDesignsInput(app, provider string, repos []model.Repository, req model.Requirement, caps []CapabilityInput, ctx Context) DesignsInput {
	return DesignsInput{
		App:          app,
		Provider:     provider,
		Repositories: buildRepoInputs(repos),
		Requirements: RequirementsBrief{
			Workload:     req.Workload,
			PeakRPS:      req.PeakRPS,
			DataClass:    req.DataClass,
			Availability: req.Availability,
		},
		Context:      ctx,
		Capabilities: caps,
	}
}

func buildRepoInputs(repos []model.Repository) []RepoInput {
	out := make([]RepoInput, 0, len(repos))
	for _, r := range repos {
		ev := r.Evidence
		services := make([]string, 0, len(ev.Services))
		for _, s := range ev.Services {
			label := s.Name
			if s.Port > 0 {
				label += fmt.Sprintf(":%d", s.Port)
			}
			services = append(services, label+" ("+s.Kind+")")
		}

		out = append(out, RepoInput{
			Name:           r.Name,
			Languages:      capList(ev.Languages, maxListItems),
			Services:       capList(services, maxListItems),
			Datastores:     capList(ev.Datastores, maxListItems),
			Messaging:      capList(ev.Messaging, maxListItems),
			ThirdParty:     capList(ev.ThirdParty, maxListItems),
			ConfigKeyCount: len(ev.ConfigKeys),
			ExistingIaC:    capList(ev.ExistingIaC, maxListItems),
		})
	}
	return out
}

// Hash is a stable fingerprint of the input, so an unchanged project is not
// re-sent to the provider.
func (in Input) Hash() string             { return hashJSON(in) }
func (in RequirementsInput) Hash() string { return hashJSON(in) }
func (in DesignsInput) Hash() string      { return hashJSON(in) }

// Marshal returns the user-message payload, trimmed to the input size cap.
func (in Input) Marshal() string             { return marshalInput(in) }
func (in RequirementsInput) Marshal() string { return marshalInput(in) }
func (in DesignsInput) Marshal() string      { return marshalInput(in) }

func hashJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func marshalInput(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	if len(b) > maxInputChars {
		return string(b[:maxInputChars])
	}
	return string(b)
}

// Client talks to an OpenAI-compatible chat completions endpoint (DeepSeek by
// default).
type Client struct {
	apiKey    string
	baseURL   string
	model     string
	maxTokens int
	timeout   time.Duration
	http      *http.Client
}

const (
	defaultModel   = "deepseek-chat"
	defaultBaseURL = "https://api.deepseek.com"
	// defaultMaxTokens is a cap, not a target: it costs nothing unless the model
	// writes that much, and the design question needs real headroom.
	defaultMaxTokens = 2500
	defaultTimeout   = 30 * time.Second

	// designMinTokens is the floor for the design question. A 2-3 design proposal
	// with resources and prose does not fit in a small budget, and a truncated
	// response is not parseable JSON.
	designMinTokens = 2000
)

// Name returns the model id, used for stored notes and logging.
func (c *Client) Name() string { return c.model }

// NewFromEnv builds a client from the environment, or returns (nil, nil) when AI
// is switched off. A missing key with the switch on is reported rather than
// silently disabling judgement.
func NewFromEnv() (Reviewer, error) {
	// Both spellings are accepted: a hyphen is easy to type and appears in the
	// sample file, but underscores are the convention.
	if !envBool(envFallback("", "AI_ENABLED", "AI-ENABLED")) {
		return nil, nil
	}

	key := strings.TrimSpace(os.Getenv("AI_API_KEY"))
	if key == "" {
		return nil, errors.New("AI_ENABLED is set but AI_API_KEY is empty")
	}

	return &Client{
		apiKey:    key,
		baseURL:   strings.TrimRight(envFallback(defaultBaseURL, "AI_BASE_URL", "AI-BASE-URL"), "/"),
		model:     envFallback(defaultModel, "AI_MODEL", "AI-MODEL"),
		maxTokens: envInt(envFallback("", "AI_MAX_TOKENS", "AI-MAX-TOKENS"), defaultMaxTokens),
		timeout:   envDuration(envFallback("", "AI_TIMEOUT", "AI-TIMEOUT"), defaultTimeout),
		http:      &http.Client{},
	}, nil
}

const systemPromptReview = `You are a pragmatic cloud solutions architect comparing candidate designs the platform already produced for one application.

Recommend exactly one and justify it as a VP of Engineering would: concrete, no marketing language. Ground every claim in the evidence and in anything the user already answered. Do not invent services or numbers.

Be terse. Respond with one json object and nothing else:
{"recommended_design": "<a given design id>", "confidence": "low|medium|high", "rationale": "<=2 sentences", "questions": ["<=4, each <=12 words"], "risks": ["<=4, each <=12 words"], "notes": "<=2 sentences"}`

const systemPromptRequirements = `You are a pragmatic cloud solutions architect reading evidence about one application before any infrastructure has been designed.

Derive what it needs from the evidence and from anything the user already answered. Where the code cannot tell you, ask a short question instead of guessing. Do not invent services.

Be terse. Respond with one json object and nothing else:
{"workload": "http_api|worker|static_site", "peak_rps": <int, 0 if unknown>, "data_class": "public|internal|confidential|regulated|unknown", "availability": "99|99.9|99.95|99.99", "questions": ["<=6, each <=12 words"], "notes": "<=2 sentences"}`

const systemPromptDesigns = `You are a pragmatic cloud solutions architect. Propose 2 to 3 infrastructure designs for one application, using ONLY "type" values from the capability list you are given.

Rules:
- Never invent a type. Each design must be coherent and deployable: an entry point, a compute layer, and the data, messaging and platform capabilities it needs.
- Make the designs differ in cost and resilience.
- Ground everything in the evidence and in anything the user already answered. No prices, no marketing language.
- Be terse: point form, short lines, no filler.

Respond with one json object and nothing else:
{"designs": [{"id": "A", "name": "<=3 words", "summary": "<=12 words", "resources": [{"type": "<from the list>", "label": "<=3 words"}], "pros": ["<=4, each <=10 words"], "cons": ["<=4, each <=10 words"], "assumptions": ["<=3, each <=10 words"]}], "recommended_design": "<an id>", "confidence": "low|medium|high", "rationale": "<=2 sentences", "risks": ["<=4, each <=10 words"], "questions": ["<=4, each <=10 words"], "notes": "<=2 sentences"}`

// Review sends the input and parses the model's design assessment.
func (c *Client) Review(ctx context.Context, in Input) (Review, Usage, error) {
	var review Review
	usage, err := c.complete(ctx, systemPromptReview,
		"Assess this application and recommend one design. Respond as json.\n\n"+in.Marshal(), c.maxTokens, &review)
	if err != nil {
		return Review{}, Usage{}, err
	}
	review.sanitize(in)
	return review, usage, nil
}

// AdviseRequirements asks the first question: what does this application need,
// from evidence alone?
func (c *Client) AdviseRequirements(ctx context.Context, in RequirementsInput) (RequirementAdvice, Usage, error) {
	var advice RequirementAdvice
	usage, err := c.complete(ctx, systemPromptRequirements,
		"Read this evidence and derive the requirements. Respond as json.\n\n"+in.Marshal(), c.maxTokens, &advice)
	if err != nil {
		return RequirementAdvice{}, Usage{}, err
	}
	advice.sanitize()
	return advice, usage, nil
}

// ProposeDesigns asks the model for its own designs, constrained to the
// capability vocabulary it was given.
func (c *Client) ProposeDesigns(ctx context.Context, in DesignsInput) (DesignProposal, Usage, error) {
	budget := c.maxTokens
	if budget < designMinTokens {
		budget = designMinTokens
	}

	var proposal DesignProposal
	usage, err := c.complete(ctx, systemPromptDesigns,
		"Propose infrastructure designs for this application using only the listed capability types. Respond as json.\n\n"+in.Marshal(), budget, &proposal)
	if err != nil {
		return DesignProposal{}, Usage{}, err
	}
	proposal.sanitize(in)
	return proposal, usage, nil
}

// complete performs one chat request and decodes the JSON content into out. Every
// question shares it, so the wire contract and its limits live in one place.
func (c *Client) complete(ctx context.Context, system, user string, maxTokens int, out any) (Usage, error) {
	payload, err := json.Marshal(chatRequest{
		Model: c.model,
		Messages: []message{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		MaxTokens:      maxTokens,
		Temperature:    0.2,
		ResponseFormat: &responseFormat{Type: "json_object"},
		Stream:         false,
	})
	if err != nil {
		return Usage{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return Usage{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return Usage{}, fmt.Errorf("ai: request to %s failed: %w", c.baseURL, err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		// The request is never echoed back; the response body explains the refusal.
		return Usage{}, fmt.Errorf("ai: %s returned %d: %s", c.model, resp.StatusCode, clip(strings.TrimSpace(string(body)), 300))
	}

	var parsed chatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return Usage{}, fmt.Errorf("ai: decoding response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return Usage{}, errors.New("ai: response contained no choices")
	}

	choice := parsed.Choices[0]
	usage := Usage{
		PromptTokens:     parsed.Usage.PromptTokens,
		CompletionTokens: parsed.Usage.CompletionTokens,
		TotalTokens:      parsed.Usage.TotalTokens,
	}

	content := extractJSON(choice.Message.Content)
	switch {
	case strings.TrimSpace(content) == "":
		return usage, fmt.Errorf("ai: %s returned no content (finish reason: %s)", c.model, orUnknown(choice.FinishReason))
	case choice.FinishReason == "length" && !json.Valid([]byte(content)):
		// Without this the raw error is "unexpected end of JSON input", which reads
		// like a bug rather than a budget that was too small.
		return usage, fmt.Errorf("ai: %s ran out of output at %d tokens before the json was complete — raise AI_MAX_TOKENS", c.model, maxTokens)
	}
	if err := json.Unmarshal([]byte(content), out); err != nil {
		return usage, fmt.Errorf("ai: %s did not return the expected json (finish reason: %s): %w", c.model, orUnknown(choice.FinishReason), err)
	}

	return usage, nil
}

// sanitize bounds everything the model returned, and drops a recommendation that
// names a design the pipeline never produced.
func (r *Review) sanitize(in Input) {
	valid := make(map[string]bool, len(in.Designs))
	for _, d := range in.Designs {
		valid[d.ID] = true
	}
	if !valid[r.RecommendedDesign] {
		r.RecommendedDesign = ""
	}

	r.Confidence = strings.ToLower(clip(strings.TrimSpace(r.Confidence), 20))
	switch r.Confidence {
	case "low", "medium", "high":
	default:
		r.Confidence = ""
	}

	r.Rationale = clip(strings.TrimSpace(r.Rationale), maxRationale)
	r.Notes = clip(strings.TrimSpace(r.Notes), maxRationale)
	r.Questions = clipList(r.Questions, maxItemsOut, maxQuestionLen)
	r.Risks = clipList(r.Risks, maxItemsOut, maxQuestionLen)
}

// sanitize drops any requirement value outside the allowed set, so the model can
// inform the requirement but never put it into a state the rest of the pipeline
// does not understand.
func (a *RequirementAdvice) sanitize() {
	switch a.Workload {
	case "http_api", "worker", "static_site":
	default:
		a.Workload = ""
	}

	switch a.DataClass {
	case "public", "internal", "confidential", "regulated", "unknown":
	default:
		a.DataClass = ""
	}

	switch a.Availability {
	case "99", "99.9", "99.95", "99.99":
	default:
		a.Availability = ""
	}

	if a.PeakRPS < 0 || a.PeakRPS > 10_000_000 {
		a.PeakRPS = 0
	}

	a.Notes = clip(strings.TrimSpace(a.Notes), maxRationale)
	a.Questions = clipList(a.Questions, maxItemsOut, maxQuestionLen)
}

// sanitize bounds a design proposal and drops any resource whose capability type
// was not offered, so the model's output is always within the vocabulary the rest
// of the pipeline can draw and price.
func (p *DesignProposal) sanitize(in DesignsInput) {
	allowed := make(map[string]bool, len(in.Capabilities))
	for _, c := range in.Capabilities {
		allowed[c.Type] = true
	}

	if len(p.Designs) > maxDesigns {
		p.Designs = p.Designs[:maxDesigns]
	}

	kept := p.Designs[:0]
	for _, d := range p.Designs {
		d.Name = clip(strings.TrimSpace(d.Name), 60)
		d.Summary = clip(strings.TrimSpace(d.Summary), 400)
		d.Pros = clipList(d.Pros, maxItemsOut, maxQuestionLen)
		d.Cons = clipList(d.Cons, maxItemsOut, maxQuestionLen)
		d.Assumptions = clipList(d.Assumptions, maxItemsOut, maxQuestionLen)

		resources := make([]ProposedResource, 0, len(d.Resources))
		for _, r := range d.Resources {
			if !allowed[r.Type] {
				continue // an invented or unrenderable capability
			}
			resources = append(resources, ProposedResource{
				Type:  r.Type,
				Label: clip(strings.TrimSpace(r.Label), 40),
			})
			if len(resources) == maxResourcesPerDesign {
				break
			}
		}
		d.Resources = resources
		if len(d.Resources) == 0 {
			continue // nothing drawable; drop the design
		}
		kept = append(kept, d)
	}
	p.Designs = kept

	p.Confidence = strings.ToLower(clip(strings.TrimSpace(p.Confidence), 20))
	switch p.Confidence {
	case "low", "medium", "high":
	default:
		p.Confidence = ""
	}
	p.Rationale = clip(strings.TrimSpace(p.Rationale), maxRationale)
	p.Notes = clip(strings.TrimSpace(p.Notes), maxRationale)
	p.Risks = clipList(p.Risks, maxItemsOut, maxQuestionLen)
	p.Questions = clipList(p.Questions, maxItemsOut, maxQuestionLen)
}

// DesignsAdvisor is the third question: propose the designs themselves, rather
// than choosing among pre-built tiers. A Reviewer that also implements it gets
// asked; one that does not falls back to the tier policy.
type DesignsAdvisor interface {
	ProposeDesigns(ctx context.Context, in DesignsInput) (DesignProposal, Usage, error)
	Name() string
}

// ---- request and response shapes -------------------------------------------

type chatRequest struct {
	Model          string          `json:"model"`
	Messages       []message       `json:"messages"`
	MaxTokens      int             `json:"max_tokens"`
	Temperature    float64         `json:"temperature"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
	Stream         bool            `json:"stream"`
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

// extractJSON tolerates the ways a model wraps its answer: whitespace, a markdown
// fence, or prose before the object. Everything up to the outermost braces is the
// payload.
func extractJSON(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if i := strings.Index(s, "\n"); i >= 0 {
			s = s[i+1:]
		}
		s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "```"))
	}
	if i := strings.Index(s, "{"); i > 0 {
		s = s[i:]
	}
	if i := strings.LastIndex(s, "}"); i >= 0 && i < len(s)-1 {
		s = s[:i+1]
	}
	return strings.TrimSpace(s)
}

func orUnknown(s string) string {
	if strings.TrimSpace(s) == "" {
		return "unknown"
	}
	return s
}

// ---- helpers ---------------------------------------------------------------

func capList(in []string, n int) []string {
	if len(in) <= n {
		return in
	}
	return in[:n]
}

func clipList(in []string, maxItems, maxLen int) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(clip(s, maxLen))
		if s != "" {
			out = append(out, s)
		}
		if len(out) == maxItems {
			break
		}
	}
	return out
}

func clip(s string, max int) string {
	if len([]rune(s)) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

// envFallback returns the first non-empty value among names, or the fallback.
func envFallback(fallback string, names ...string) string {
	for _, n := range names {
		if v := strings.TrimSpace(os.Getenv(n)); v != "" {
			return v
		}
	}
	return fallback
}

func envBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func envInt(v string, fallback int) int {
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

func envDuration(v string, fallback time.Duration) time.Duration {
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}
