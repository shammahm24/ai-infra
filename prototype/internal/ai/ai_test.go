package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bredwood/architectureos-prototype/internal/model"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type captured struct {
	method, path, auth string
	body               []byte
}

func stubClient(reply string, status int, got *captured) *Client {
	c := &Client{
		apiKey:    "test-key",
		baseURL:   "https://api.example",
		model:     "deepseek-chat",
		maxTokens: defaultMaxTokens,
		timeout:   5 * time.Second,
	}
	c.http = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if got != nil {
			got.method = r.Method
			got.path = r.URL.Path
			got.auth = r.Header.Get("Authorization")
			b, _ := io.ReadAll(r.Body)
			got.body = b
		}
		return &http.Response{
			StatusCode: status,
			Body:       io.NopCloser(strings.NewReader(reply)),
			Header:     make(http.Header),
		}, nil
	})}
	return c
}

func sampleInput() Input {
	return BuildInput("checkout", "aws",
		[]model.Repository{{
			Name: "checkout-api",
			Evidence: model.Evidence{
				Languages:  []string{"node"},
				Services:   []model.Service{{Name: "app", Kind: "http_api", Port: 3000}},
				Datastores: []string{"postgresql", "cache"},
				Messaging:  []string{"queue"},
				ConfigKeys: []string{"DATABASE_URL", "REDIS_URL"},
			},
		}},
		[]model.Design{
			{ID: "A", Name: "Lean", Summary: "one zone", Cost: model.Cost{TotalUSDMonth: 738}},
			{ID: "B", Name: "Balanced", Summary: "multi-zone", Cost: model.Cost{TotalUSDMonth: 793}},
		},
		Context{},
	)
}

const okReply = `{"choices":[{"message":{"content":"{\"recommended_design\":\"B\",\"confidence\":\"medium\",\"rationale\":\"Multi-zone database matches a checkout path.\",\"questions\":[\"What peak traffic?\"],\"risks\":[\"Higher baseline cost.\"],\"notes\":\"Two datastores and a queue imply stateful work.\"}"}}],"usage":{"prompt_tokens":812,"completion_tokens":240,"total_tokens":1052}}`

// TestReviewBuildsRequestAndParsesResponse pins the wire contract: the request
// shape DeepSeek expects, and how the reply is read back.
func TestReviewBuildsRequestAndParsesResponse(t *testing.T) {
	var got captured
	c := stubClient(okReply, http.StatusOK, &got)

	review, usage, err := c.Review(context.Background(), sampleInput())
	if err != nil {
		t.Fatalf("Review: %v", err)
	}

	if got.method != http.MethodPost {
		t.Errorf("method = %s, want POST", got.method)
	}
	if got.path != "/chat/completions" {
		t.Errorf("path = %s, want /chat/completions", got.path)
	}
	if got.auth != "Bearer test-key" {
		t.Errorf("Authorization = %q, want the bearer key", got.auth)
	}

	var req chatRequest
	if err := json.Unmarshal(got.body, &req); err != nil {
		t.Fatalf("request body is not json: %v", err)
	}
	if req.Model != "deepseek-chat" {
		t.Errorf("model = %q, want deepseek-chat", req.Model)
	}
	if req.MaxTokens != defaultMaxTokens {
		t.Errorf("max_tokens = %d, want %d (the cap)", req.MaxTokens, defaultMaxTokens)
	}
	if req.Stream {
		t.Error("stream should be off")
	}
	if req.ResponseFormat == nil || req.ResponseFormat.Type != "json_object" {
		t.Errorf("response_format = %+v, want json_object", req.ResponseFormat)
	}
	if len(req.Messages) != 2 || req.Messages[0].Role != "system" || req.Messages[1].Role != "user" {
		t.Fatalf("messages = %+v, want a system and a user message", req.Messages)
	}
	if !strings.Contains(req.Messages[1].Content, `"checkout-api"`) {
		t.Error("the user message should carry the compressed evidence, not source files")
	}

	if review.RecommendedDesign != "B" {
		t.Errorf("recommended = %q, want B", review.RecommendedDesign)
	}
	if review.Confidence != "medium" {
		t.Errorf("confidence = %q, want medium", review.Confidence)
	}
	if len(review.Questions) != 1 || len(review.Risks) != 1 {
		t.Errorf("questions/risks = %v/%v, want one each", review.Questions, review.Risks)
	}
	if usage.PromptTokens != 812 || usage.CompletionTokens != 240 || usage.TotalTokens != 1052 {
		t.Errorf("usage = %+v, want the provider's numbers", usage)
	}
}

// TestSanitizeRejectsUnknownDesignAndCaps checks that a hallucinated design id is
// dropped and oversized prose is clipped.
func TestSanitizeRejectsUnknownDesignAndCaps(t *testing.T) {
	long := strings.Repeat("x", maxRationale+500)
	inner := mustJSON(map[string]any{
		"recommended_design": "Z",
		"confidence":         "VERY HIGH",
		"rationale":          long,
		"questions":          []string{"a", "b"},
		"risks":              []string{},
		"notes":              "ok",
	})
	quoted, err := json.Marshal(inner) // the content field is a JSON *string*
	if err != nil {
		t.Fatal(err)
	}
	reply := `{"choices":[{"message":{"content":` + string(quoted) + `}}],"usage":{}}`

	c := stubClient(reply, http.StatusOK, nil)
	review, _, err := c.Review(context.Background(), sampleInput())
	if err != nil {
		t.Fatalf("Review: %v", err)
	}

	if review.RecommendedDesign != "" {
		t.Errorf("a design id that was never offered should be dropped, got %q", review.RecommendedDesign)
	}
	if review.Confidence != "" {
		t.Errorf("an out-of-range confidence should be dropped, got %q", review.Confidence)
	}
	if len([]rune(review.Rationale)) != maxRationale {
		t.Errorf("rationale length = %d, want it clipped to %d", len([]rune(review.Rationale)), maxRationale)
	}
}

// TestAdviseRequirements pins the second question's wire contract and that
// out-of-set values are dropped rather than trusted.
func TestAdviseRequirements(t *testing.T) {
	inner := mustJSON(map[string]any{
		"workload":     "banana",
		"peak_rps":     500,
		"data_class":   "confidential",
		"availability": "99.999",
		"questions":    []string{"Does it store card data?"},
		"notes":        "stateful request path",
	})
	quoted, err := json.Marshal(inner)
	if err != nil {
		t.Fatal(err)
	}
	reply := `{"choices":[{"message":{"content":` + string(quoted) + `}}],"usage":{"prompt_tokens":21,"completion_tokens":6,"total_tokens":27}}`

	var got captured
	c := stubClient(reply, http.StatusOK, &got)

	in := BuildRequirementsInput("checkout", "aws", sampleInputRepos(), Context{Brief: Brief{BudgetUSDMonth: 900, DailyActiveUsers: 5000}})
	advice, usage, err := c.AdviseRequirements(context.Background(), in)
	if err != nil {
		t.Fatalf("AdviseRequirements: %v", err)
	}

	if advice.Workload != "" {
		t.Errorf("workload %q is not an allowed value and should be dropped", advice.Workload)
	}
	if advice.Availability != "" {
		t.Errorf("availability %q is not in the allowed set and should be dropped", advice.Availability)
	}
	if advice.DataClass != "confidential" {
		t.Errorf("data_class = %q, want confidential", advice.DataClass)
	}
	if advice.PeakRPS != 500 {
		t.Errorf("peak_rps = %d, want 500", advice.PeakRPS)
	}
	if usage.TotalTokens != 27 {
		t.Errorf("usage = %+v, want the provider's numbers", usage)
	}

	var req chatRequest
	if err := json.Unmarshal(got.body, &req); err != nil {
		t.Fatalf("request body is not json: %v", err)
	}
	if !strings.Contains(req.Messages[1].Content, `"checkout-api"`) {
		t.Error("the requirements message should carry the evidence")
	}
}

func sampleInputRepos() []model.Repository {
	return []model.Repository{{
		Name: "checkout-api",
		Evidence: model.Evidence{
			Languages:  []string{"node"},
			Datastores: []string{"postgresql"},
		},
	}}
}

// TestProposeDesignsDropsUnknownTypesAndCaps pins that a model proposal is
// constrained to the offered capabilities, and that unusable designs are dropped.
func TestProposeDesignsDropsUnknownTypesAndCaps(t *testing.T) {
	in := DesignsInput{
		App: "checkout", Provider: "aws",
		Capabilities: []CapabilityInput{
			{Type: "compute.container_service", Label: "Containers"},
			{Type: "edge.load_balancer", Label: "Load balancer"},
		},
	}

	design := func(id string, types ...string) map[string]any {
		res := make([]map[string]string, 0, len(types))
		for _, ty := range types {
			res = append(res, map[string]string{"type": ty, "label": ty})
		}
		return map[string]any{"id": id, "name": "n" + id, "summary": "s", "resources": res}
	}

	inner := mustJSON(map[string]any{
		"designs": []any{
			design("A", "compute.container_service", "edge.load_balancer", "compute.magic"),
			design("B", "compute.magic"), // only an invented type -> the design is dropped
			design("C", "edge.load_balancer"),
			design("D", "edge.load_balancer"), // beyond the cap
		},
		"recommended_design": "A", "confidence": "high", "rationale": "r",
	})
	quoted, err := json.Marshal(inner)
	if err != nil {
		t.Fatal(err)
	}
	reply := `{"choices":[{"message":{"content":` + string(quoted) + `}}],"usage":{}}`

	c := stubClient(reply, http.StatusOK, nil)
	proposal, _, err := c.ProposeDesigns(context.Background(), in)
	if err != nil {
		t.Fatalf("ProposeDesigns: %v", err)
	}

	if len(proposal.Designs) != 2 {
		t.Fatalf("designs = %d, want 2 (one dropped for an invented type, one over the cap)", len(proposal.Designs))
	}
	for _, d := range proposal.Designs {
		for _, r := range d.Resources {
			if r.Type == "compute.magic" {
				t.Errorf("design %s kept an invented capability", d.ID)
			}
		}
	}
	if len(proposal.Designs[0].Resources) != 2 {
		t.Errorf("design A resources = %d, want 2", len(proposal.Designs[0].Resources))
	}
}

// TestTruncatedResponseIsExplained turns the confusing "unexpected end of JSON
// input" into an actionable message: the output budget was too small.
func TestTruncatedResponseIsExplained(t *testing.T) {
	reply := `{"choices":[{"message":{"content":"{\"designs\":[{\"id\":\"A\""},"finish_reason":"length"}],"usage":{"completion_tokens":700}}`
	c := stubClient(reply, http.StatusOK, nil)

	_, _, err := c.Review(context.Background(), sampleInput())
	if err == nil {
		t.Fatal("want an error on a truncated response")
	}
	if !strings.Contains(err.Error(), "ran out of output") {
		t.Errorf("error = %v, want a message about the output limit", err)
	}
}

// TestEmptyContentIsExplained covers the other truncation shape: no content at all.
func TestEmptyContentIsExplained(t *testing.T) {
	reply := `{"choices":[{"message":{"content":""},"finish_reason":"stop"}],"usage":{}}`
	c := stubClient(reply, http.StatusOK, nil)

	if _, _, err := c.Review(context.Background(), sampleInput()); err == nil || !strings.Contains(err.Error(), "no content") {
		t.Errorf("error = %v, want a message about empty content", err)
	}
}

// TestFencedJSONIsAccepted pins that a model which wraps its answer in a markdown
// fence is still understood.
func TestFencedJSONIsAccepted(t *testing.T) {
	content := "```json\n{\"recommended_design\":\"A\",\"confidence\":\"high\",\"rationale\":\"r\",\"questions\":[],\"risks\":[],\"notes\":\"n\"}\n```"
	quoted, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	reply := `{"choices":[{"message":{"content":` + string(quoted) + `},"finish_reason":"stop"}],"usage":{}}`

	c := stubClient(reply, http.StatusOK, nil)
	review, _, err := c.Review(context.Background(), sampleInput())
	if err != nil {
		t.Fatalf("Review: %v", err)
	}
	if review.RecommendedDesign != "A" {
		t.Errorf("recommended = %q, want A", review.RecommendedDesign)
	}
}

// TestDesignsQuestionGetsEnoughOutputBudget pins the floor: even with a tiny
// configured cap, the design question is given room to finish its json.
func TestDesignsQuestionGetsEnoughOutputBudget(t *testing.T) {
	inner := mustJSON(map[string]any{
		"designs": []any{map[string]any{
			"id": "A", "name": "n", "summary": "s",
			"resources": []any{map[string]string{"type": "compute.container_service", "label": "api"}},
		}},
		"recommended_design": "A", "confidence": "high", "rationale": "r",
	})
	quoted, err := json.Marshal(inner)
	if err != nil {
		t.Fatal(err)
	}
	reply := `{"choices":[{"message":{"content":` + string(quoted) + `},"finish_reason":"stop"}],"usage":{}}`

	var got captured
	c := stubClient(reply, http.StatusOK, &got)
	c.maxTokens = 100 // deliberately too small

	in := DesignsInput{Capabilities: []CapabilityInput{{Type: "compute.container_service", Label: "Containers"}}}
	if _, _, err := c.ProposeDesigns(context.Background(), in); err != nil {
		t.Fatalf("ProposeDesigns: %v", err)
	}

	var req chatRequest
	if err := json.Unmarshal(got.body, &req); err != nil {
		t.Fatalf("request body is not json: %v", err)
	}
	if req.MaxTokens < designMinTokens {
		t.Errorf("designs max_tokens = %d, want at least %d", req.MaxTokens, designMinTokens)
	}
}

// TestProviderErrorIsReported checks a non-200 does not get mistaken for a review.
func TestProviderErrorIsReported(t *testing.T) {
	c := stubClient(`{"error":"unauthorized"}`, http.StatusUnauthorized, nil)
	if _, _, err := c.Review(context.Background(), sampleInput()); err == nil {
		t.Fatal("want an error on 401")
	}
}

// TestGating covers the switch: off means no client, on without a key is an error.
func TestGating(t *testing.T) {
	t.Setenv("AI_API_KEY", "secret")

	t.Run("disabled", func(t *testing.T) {
		t.Setenv("AI_ENABLED", "false")
		r, err := NewFromEnv()
		if err != nil || r != nil {
			t.Fatalf("want (nil, nil) when disabled, got (%v, %v)", r, err)
		}
	})

	t.Run("enabled", func(t *testing.T) {
		t.Setenv("AI_ENABLED", "true")
		r, err := NewFromEnv()
		if err != nil || r == nil {
			t.Fatalf("want a reviewer when enabled, got (%v, %v)", r, err)
		}
	})

	t.Run("defaults", func(t *testing.T) {
		t.Setenv("AI_ENABLED", "true")
		t.Setenv("AI_MODEL", "")
		t.Setenv("AI_BASE_URL", "")
		t.Setenv("AI_MAX_TOKENS", "")
		t.Setenv("AI_TIMEOUT", "")
		r, err := NewFromEnv()
		if err != nil {
			t.Fatalf("NewFromEnv: %v", err)
		}
		c, ok := r.(*Client)
		if !ok {
			t.Fatalf("got %T, want *Client", r)
		}
		if c.model != defaultModel || c.baseURL != defaultBaseURL {
			t.Errorf("model/base = %q/%q, want %q/%q", c.model, c.baseURL, defaultModel, defaultBaseURL)
		}
		if c.maxTokens != defaultMaxTokens || c.timeout != defaultTimeout {
			t.Errorf("maxTokens/timeout = %d/%v, want %d/%v", c.maxTokens, c.timeout, defaultMaxTokens, defaultTimeout)
		}
	})

	t.Run("hyphenated switch", func(t *testing.T) {
		t.Setenv("AI_ENABLED", "")
		t.Setenv("AI-ENABLED", "true")
		if r, err := NewFromEnv(); err != nil || r == nil {
			t.Fatalf("want a reviewer for AI-ENABLED, got (%v, %v)", r, err)
		}
	})

	t.Run("enabled without key", func(t *testing.T) {
		t.Setenv("AI_ENABLED", "true")
		t.Setenv("AI_API_KEY", "")
		if _, err := NewFromEnv(); err == nil {
			t.Fatal("want an error when enabled without a key")
		}
	})
}

// TestBuildInputCapsAndHash pins the token-control guarantees: bounded lists, a
// bounded payload, and a hash that only moves when the input does.
func TestBuildInputCapsAndHash(t *testing.T) {
	many := make([]string, 0, 50)
	for i := 0; i < 50; i++ {
		many = append(many, strings.Repeat("d", 10))
	}

	repos := []model.Repository{{Name: "big", Evidence: model.Evidence{
		Languages:   many,
		Services:    make([]model.Service, 40),
		ThirdParty:  many,
		ConfigKeys:  many,
		ExistingIaC: many,
		Datastores:  many,
	}}}
	designs := []model.Design{{ID: "A", Name: "Lean", Resources: manyResources(100)}}

	in := BuildInput("big", "aws", repos, designs, Context{})
	if len(in.Repositories[0].Languages) != maxListItems {
		t.Errorf("languages = %d items, want capped at %d", len(in.Repositories[0].Languages), maxListItems)
	}
	if len(in.Repositories[0].Services) != maxListItems {
		t.Errorf("services = %d items, want capped at %d", len(in.Repositories[0].Services), maxListItems)
	}
	if len(in.Designs[0].Resources) != maxResources {
		t.Errorf("resources = %d, want capped at %d", len(in.Designs[0].Resources), maxResources)
	}

	h1 := in.Hash()
	if h1 == "" {
		t.Fatal("hash is empty")
	}
	if again := BuildInput("big", "aws", repos, designs, Context{}).Hash(); again != h1 {
		t.Error("hash should be stable for identical input")
	}

	repos[0].Evidence.Languages[0] = "go"
	if changed := BuildInput("big", "aws", repos, designs, Context{}).Hash(); changed == h1 {
		t.Error("hash should change when the evidence changes")
	}
}

func manyResources(n int) []model.Resource {
	out := make([]model.Resource, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, model.Resource{ID: "r", Type: "compute.vm"})
	}
	return out
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}
