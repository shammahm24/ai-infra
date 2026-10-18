// Package store persists projects in SQLite.
//
// SQLite is deliberate for this stage: a single file, no service to run, and a
// schema that already matches the eventual shape — a project holding
// repositories, evidence, requirements, designs and artifacts, with a timeline
// for the tracking that comes later. Swapping it for Postgres should be a driver
// change, not a rewrite.
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bredwood/architectureos-prototype/internal/model"

	_ "modernc.org/sqlite"
)

const schema = `
create table if not exists projects (
  id         text primary key,
  name       text not null unique,
  phase      text not null default 'discovery',
  budget_usd_month integer not null default 0,
  expected_users   integer not null default 0,
  created_at text not null
);

create table if not exists repositories (
  id          text primary key,
  project_id  text not null references projects(id) on delete cascade,
  name        text not null,
  source      text not null,
  analysed_at text,
  evidence    text not null default '{}',
  unique (project_id, name)
);

create table if not exists requirements (
  project_id text primary key references projects(id) on delete cascade,
  payload    text not null,
  updated_at text not null
);

create table if not exists designs (
  id             text primary key,
  project_id     text not null references projects(id) on delete cascade,
  code           text not null,
  name           text not null,
  provider       text not null,
  region         text not null,
  cost_usd_month real not null default 0,
  payload        text not null,
  selected       integer not null default 0,
  created_at     text not null,
  unique (project_id, code)
);

create table if not exists artifacts (
  id         text primary key,
  design_id  text not null references designs(id) on delete cascade,
  kind       text not null,
  body       text not null,
  created_at text not null,
  unique (design_id, kind)
);

create table if not exists timeline (
  id         integer primary key autoincrement,
  project_id text not null references projects(id) on delete cascade,
  at         text not null,
  kind       text not null,
  detail     text not null default ''
);

create index if not exists timeline_project_idx on timeline (project_id, at desc);

create table if not exists ai_notes (
  id                text primary key,
  project_id        text not null references projects(id) on delete cascade,
  kind              text not null default 'recommendation',
  model             text not null,
  input_hash        text not null,
  prompt_tokens     integer not null default 0,
  completion_tokens integer not null default 0,
  payload           text not null,
  created_at        text not null
);

create index if not exists ai_notes_project_idx on ai_notes (project_id, created_at desc);

create table if not exists checklist_items (
  project_id  text not null references projects(id) on delete cascade,
  design_code text not null,
  step_order  integer not null,
  done        integer not null default 0,
  updated_at  text not null,
  primary key (project_id, design_code, step_order)
);

-- Which setup steps the user has explicitly confirmed (analysis reviewed,
-- requirements answered). Steps that are evident from data (a repository exists,
-- a design is selected) are derived instead of stored.
create table if not exists project_steps (
  project_id text not null references projects(id) on delete cascade,
  step       text not null,
  done       integer not null default 0,
  updated_at text not null,
  primary key (project_id, step)
);

-- Answers to the open questions. They are part of the model's input, so a change
-- here re-runs the design question.
create table if not exists answers (
  project_id text not null references projects(id) on delete cascade,
  question   text not null,
  answer     text not null default '',
  updated_at text not null,
  primary key (project_id, question)
);
`

// Store is a handle on the SQLite database.
type Store struct {
	db *sql.DB
}

// Open creates or opens the database, ensuring the parent directory exists.
func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("creating database directory: %w", err)
		}
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}

	// Foreign keys are off by default in SQLite, and WAL keeps reads from
	// blocking the writer.
	for _, pragma := range []string{
		"pragma foreign_keys = on",
		"pragma journal_mode = wal",
		"pragma busy_timeout = 5000",
	} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("%s: %w", pragma, err)
		}
	}

	s := &Store{db: db}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("applying schema: %w", err)
	}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrating schema: %w", err)
	}

	return s, nil
}

// migrate brings an older database up to the current schema. `create table if
// not exists` handles new databases; columns added later need this.
func (s *Store) migrate() error {
	columns := []struct{ table, column, ddl string }{
		{"projects", "phase", `alter table projects add column phase text not null default 'discovery'`},
		{"projects", "budget_usd_month", `alter table projects add column budget_usd_month integer not null default 0`},
		{"projects", "expected_users", `alter table projects add column expected_users integer not null default 0`},
		{"ai_notes", "kind", `alter table ai_notes add column kind text not null default 'recommendation'`},
	}
	for _, c := range columns {
		if err := s.addColumn(c.table, c.column, c.ddl); err != nil {
			return err
		}
	}

	// Created after the column exists, so this is safe on an older database.
	_, err := s.db.Exec(`create index if not exists ai_notes_kind_idx on ai_notes (project_id, kind, created_at desc)`)
	return err
}

func (s *Store) addColumn(table, column, ddl string) error {
	has, err := s.columnExists(table, column)
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	_, err = s.db.Exec(ddl)
	return err
}

func (s *Store) columnExists(table, column string) (bool, error) {
	rows, err := s.db.Query(`select name from pragma_table_info(?)`, table)
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

// Close releases the database handle.
func (s *Store) Close() error { return s.db.Close() }

// Reset removes every project, which is what a demo wants between runs.
func (s *Store) Reset() error {
	_, err := s.db.Exec(`delete from projects`)
	return err
}

// UpsertProject inserts a project or returns the existing one with the same name.
func (s *Store) UpsertProject(name string) (model.Project, error) {
	// daily_active_users is stored in the expected_users column: the column name is
	// historical, the meaning is what the brief asks for.
	const selectExisting = `select id, name, phase, budget_usd_month, expected_users, created_at from projects where name = ?`
	var p model.Project
	var created string

	err := s.db.QueryRow(selectExisting, name).Scan(&p.ID, &p.Name, &p.Phase, &p.BudgetUSDMonth, &p.DailyActiveUsers, &created)
	if err == nil {
		p.CreatedAt, _ = time.Parse(time.RFC3339, created)
		return p, nil
	}
	if err != sql.ErrNoRows {
		return model.Project{}, err
	}

	p = model.Project{ID: "prj_" + shortID(), Name: name, Phase: model.PhaseDiscovery, CreatedAt: time.Now().UTC()}
	if _, err := s.db.Exec(
		`insert into projects (id, name, phase, budget_usd_month, expected_users, created_at) values (?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.Phase, p.BudgetUSDMonth, p.DailyActiveUsers, p.CreatedAt.Format(time.RFC3339),
	); err != nil {
		return model.Project{}, err
	}
	return p, nil
}

// Project returns one project by id.
func (s *Store) Project(id string) (model.Project, bool, error) {
	var p model.Project
	var created string
	err := s.db.QueryRow(
		`select id, name, phase, budget_usd_month, expected_users, created_at from projects where id = ?`, id,
	).Scan(&p.ID, &p.Name, &p.Phase, &p.BudgetUSDMonth, &p.DailyActiveUsers, &created)
	if err == sql.ErrNoRows {
		return model.Project{}, false, nil
	}
	if err != nil {
		return model.Project{}, false, err
	}
	p.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return p, true, nil
}

// SetProjectBrief records the constraints the user supplied.
func (s *Store) SetProjectBrief(id string, budgetUSDMonth, dailyActiveUsers int) error {
	_, err := s.db.Exec(
		`update projects set budget_usd_month = ?, expected_users = ? where id = ?`,
		budgetUSDMonth, dailyActiveUsers, id)
	return err
}

// DeleteProject removes a project and everything hanging off it. Child rows go
// with it through the foreign keys set up in the schema.
func (s *Store) DeleteProject(id string) error {
	_, err := s.db.Exec(`delete from projects where id = ?`, id)
	return err
}

// Checklist returns which deploy steps are marked done for a design.
func (s *Store) Checklist(projectID, designCode string) (map[int]bool, error) {
	rows, err := s.db.Query(
		`select step_order, done from checklist_items where project_id = ? and design_code = ?`,
		projectID, designCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[int]bool{}
	for rows.Next() {
		var order, done int
		if err := rows.Scan(&order, &done); err != nil {
			return nil, err
		}
		out[order] = done == 1
	}
	return out, rows.Err()
}

// SaveChecklist replaces the stored progress for a design. Replacing rather than
// merging keeps the ticks exactly what the user submitted, so unticking works.
func (s *Store) SaveChecklist(projectID, designCode string, doneOrders []int) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(
		`delete from checklist_items where project_id = ? and design_code = ?`, projectID, designCode); err != nil {
		return err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	for _, order := range doneOrders {
		if _, err := tx.Exec(
			`insert into checklist_items (project_id, design_code, step_order, done, updated_at) values (?, ?, ?, 1, ?)`,
			projectID, designCode, order, now); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// ResetChecklist clears a design's deploy progress. It is called when the
// infrastructure code changes, so the steps are re-run against what will
// actually be applied rather than a superseded revision.
func (s *Store) ResetChecklist(projectID, designCode string) error {
	_, err := s.db.Exec(
		`delete from checklist_items where project_id = ? and design_code = ?`, projectID, designCode)
	return err
}

// ListProjects returns every project with the state the projects list shows.
func (s *Store) ListProjects() ([]model.ProjectSummary, error) {
	rows, err := s.db.Query(`
		select p.id, p.name, p.phase, p.created_at,
		  (select count(*) from repositories r where r.project_id = p.id),
		  (select count(*) from requirements q where q.project_id = p.id),
		  coalesce((select code from designs d where d.project_id = p.id and d.selected = 1 limit 1), ''),
		  coalesce((select name from designs d where d.project_id = p.id and d.selected = 1 limit 1), '')
		from projects p
		order by p.created_at desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.ProjectSummary
	for rows.Next() {
		var pr model.ProjectSummary
		var created string
		var reqs int
		if err := rows.Scan(&pr.Project.ID, &pr.Project.Name, &pr.Project.Phase, &created,
			&pr.RepoCount, &reqs, &pr.SelectedCode, &pr.SelectedName); err != nil {
			return nil, err
		}
		pr.Project.CreatedAt, _ = time.Parse(time.RFC3339, created)
		pr.HasRequirements = reqs > 0
		out = append(out, pr)
	}
	return out, rows.Err()
}

// SetPhase records which phase a project is in.
func (s *Store) SetPhase(projectID, phase string) error {
	_, err := s.db.Exec(`update projects set phase = ? where id = ?`, phase, projectID)
	return err
}

// SelectDesign marks one design as chosen and clears the others, so a project
// always has at most one selected design.
func (s *Store) SelectDesign(projectID, code string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`update designs set selected = 0 where project_id = ?`, projectID); err != nil {
		return err
	}
	if _, err := tx.Exec(`update designs set selected = 1 where project_id = ? and code = ?`, projectID, code); err != nil {
		return err
	}
	return tx.Commit()
}

// UpsertRepository stores a repository and its evidence.
func (s *Store) UpsertRepository(r model.Repository) error {
	evidence, err := json.Marshal(r.Evidence)
	if err != nil {
		return err
	}

	_, err = s.db.Exec(`
		insert into repositories (id, project_id, name, source, analysed_at, evidence)
		values (?, ?, ?, ?, ?, ?)
		on conflict (project_id, name) do update set
		  source = excluded.source,
		  analysed_at = excluded.analysed_at,
		  evidence = excluded.evidence
	`, "repo_"+shortID(), r.ProjectID, r.Name, r.Source, r.AnalysedAt.Format(time.RFC3339), string(evidence))
	return err
}

// ListRepositories returns a project's repositories, newest analysis first.
func (s *Store) ListRepositories(projectID string) ([]model.Repository, error) {
	rows, err := s.db.Query(`
		select id, project_id, name, source, coalesce(analysed_at, ''), evidence
		from repositories where project_id = ? order by name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Repository
	for rows.Next() {
		var r model.Repository
		var analysed, evidence string
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.Name, &r.Source, &analysed, &evidence); err != nil {
			return nil, err
		}
		r.AnalysedAt, _ = time.Parse(time.RFC3339, analysed)
		if err := json.Unmarshal([]byte(evidence), &r.Evidence); err != nil {
			return nil, fmt.Errorf("repository %s evidence: %w", r.Name, err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveRequirements stores the derived requirements for a project.
func (s *Store) SaveRequirements(projectID string, req model.Requirement) error {
	payload, err := json.Marshal(req)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		insert into requirements (project_id, payload, updated_at) values (?, ?, ?)
		on conflict (project_id) do update set payload = excluded.payload, updated_at = excluded.updated_at
	`, projectID, string(payload), time.Now().UTC().Format(time.RFC3339))
	return err
}

// Requirements reads back the stored requirements for a project.
func (s *Store) Requirements(projectID string) (model.Requirement, bool, error) {
	var payload string
	err := s.db.QueryRow(`select payload from requirements where project_id = ?`, projectID).Scan(&payload)
	if err == sql.ErrNoRows {
		return model.Requirement{}, false, nil
	}
	if err != nil {
		return model.Requirement{}, false, err
	}
	var req model.Requirement
	if err := json.Unmarshal([]byte(payload), &req); err != nil {
		return model.Requirement{}, false, err
	}
	return req, true, nil
}

// SaveDesign upserts a design and returns its storage id.
func (s *Store) SaveDesign(projectID string, d model.Design) (string, error) {
	payload, err := json.Marshal(d)
	if err != nil {
		return "", err
	}
	id := projectID + "/" + d.ID

	_, err = s.db.Exec(`
		insert into designs (id, project_id, code, name, provider, region, cost_usd_month, payload, created_at)
		values (?, ?, ?, ?, ?, ?, ?, ?, ?)
		on conflict (project_id, code) do update set
		  name = excluded.name,
		  provider = excluded.provider,
		  region = excluded.region,
		  cost_usd_month = excluded.cost_usd_month,
		  payload = excluded.payload
	`, id, projectID, d.ID, d.Name, d.Provider, d.Region, d.Cost.TotalUSDMonth, string(payload), time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return "", err
	}
	return id, nil
}

// ---- setup steps and question answers --------------------------------------

// StepDone reports whether the user has confirmed a setup step.
func (s *Store) StepDone(projectID, step string) (bool, error) {
	var done int
	err := s.db.QueryRow(
		`select done from project_steps where project_id = ? and step = ?`, projectID, step).Scan(&done)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return done == 1, nil
}

// SetStepDone records a step confirmation.
func (s *Store) SetStepDone(projectID, step string, done bool) error {
	value := 0
	if done {
		value = 1
	}
	_, err := s.db.Exec(`
		insert into project_steps (project_id, step, done, updated_at) values (?, ?, ?, ?)
		on conflict (project_id, step) do update set done = excluded.done, updated_at = excluded.updated_at`,
		projectID, step, value, time.Now().UTC().Format(time.RFC3339))
	return err
}

// Answers returns the stored answer for every question the user has touched.
func (s *Store) Answers(projectID string) (map[string]string, error) {
	rows, err := s.db.Query(`select question, answer from answers where project_id = ?`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]string{}
	for rows.Next() {
		var q, a string
		if err := rows.Scan(&q, &a); err != nil {
			return nil, err
		}
		out[q] = a
	}
	return out, rows.Err()
}

// SaveAnswers replaces the stored answers.
func (s *Store) SaveAnswers(projectID string, answers map[string]string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`delete from answers where project_id = ?`, projectID); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for q, a := range answers {
		if strings.TrimSpace(q) == "" {
			continue
		}
		if _, err := tx.Exec(
			`insert into answers (project_id, question, answer, updated_at) values (?, ?, ?, ?)`,
			projectID, q, a, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SaveDesignArtifact overwrites one artifact of a design, which is how an edited
// IaC file is persisted.
func (s *Store) SaveDesignArtifact(projectID, code string, kind model.ArtifactKind, body string) error {
	var id string
	err := s.db.QueryRow(
		`select id from designs where project_id = ? and code = ?`, projectID, code).Scan(&id)
	if err == sql.ErrNoRows {
		return fmt.Errorf("design %s not found", code)
	}
	if err != nil {
		return err
	}
	return s.SaveArtifact(id, kind, body)
}

// PruneDesigns removes designs whose code is no longer produced, so a project
// never shows a stale option alongside the current set. Artifacts go with them.
func (s *Store) PruneDesigns(projectID string, keepCodes []string) error {
	if len(keepCodes) == 0 {
		_, err := s.db.Exec(`delete from designs where project_id = ?`, projectID)
		return err
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(keepCodes)), ",")
	args := make([]any, 0, len(keepCodes)+1)
	args = append(args, projectID)
	for _, code := range keepCodes {
		args = append(args, code)
	}

	_, err := s.db.Exec(
		`delete from designs where project_id = ? and code not in (`+placeholders+`)`, args...)
	return err
}

// SaveArtifact stores a generated artifact against a design.
func (s *Store) SaveArtifact(designID string, kind model.ArtifactKind, body string) error {
	_, err := s.db.Exec(`
		insert into artifacts (id, design_id, kind, body, created_at)
		values (?, ?, ?, ?, ?)
		on conflict (design_id, kind) do update set body = excluded.body
	`, "art_"+shortID(), designID, string(kind), body, time.Now().UTC().Format(time.RFC3339))
	return err
}

// DesignArtifact pairs a stored design with its generated artifacts.
type DesignArtifact struct {
	Design    model.Design
	Selected  bool
	Diagram   string
	Terraform string
	Runbook   string
}

// Designs returns a project's designs in code order, with any stored artifacts.
func (s *Store) Designs(projectID string) ([]DesignArtifact, error) {
	rows, err := s.db.Query(`
		select id, payload, selected from designs where project_id = ? order by code`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type row struct {
		id       string
		payload  string
		selected int
	}
	var collected []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.payload, &r.selected); err != nil {
			return nil, err
		}
		collected = append(collected, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]DesignArtifact, 0, len(collected))
	for _, r := range collected {
		var d model.Design
		if err := json.Unmarshal([]byte(r.payload), &d); err != nil {
			return nil, fmt.Errorf("design %s: %w", r.id, err)
		}

		da := DesignArtifact{Design: d, Selected: r.selected == 1}
		arts, err := s.artifactsFor(r.id)
		if err != nil {
			return nil, err
		}
		da.Terraform = arts[model.ArtifactTerraform]
		da.Diagram = arts[model.ArtifactDiagram]
		da.Runbook = arts[model.ArtifactRunbook]
		out = append(out, da)
	}

	return out, nil
}

func (s *Store) artifactsFor(designID string) (map[model.ArtifactKind]string, error) {
	rows, err := s.db.Query(`select kind, body from artifacts where design_id = ?`, designID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[model.ArtifactKind]string{}
	for rows.Next() {
		var kind, body string
		if err := rows.Scan(&kind, &body); err != nil {
			return nil, err
		}
		out[model.ArtifactKind(kind)] = body
	}
	return out, rows.Err()
}

// Event is one entry in a project's timeline.
type Event struct {
	At     time.Time
	Kind   string
	Detail string
}

// AINote is stored model output: metadata plus an opaque JSON payload. Kind
// distinguishes the two questions the model is asked (recommendation vs
// requirements), each cached under its own input hash.
type AINote struct {
	Kind             string
	Model            string
	InputHash        string
	PromptTokens     int
	CompletionTokens int
	Payload          []byte
	CreatedAt        time.Time
}

// SaveAINote records one model output, so the same input is never sent to the
// provider twice.
func (s *Store) SaveAINote(projectID string, n AINote) error {
	_, err := s.db.Exec(`
		insert into ai_notes (id, project_id, kind, model, input_hash, prompt_tokens, completion_tokens, payload, created_at)
		values (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"ai_"+shortID(), projectID, n.Kind, n.Model, n.InputHash, n.PromptTokens, n.CompletionTokens,
		string(n.Payload), time.Now().UTC().Format(time.RFC3339))
	return err
}

// LatestAINote returns the most recent note of a kind for a project, if any.
func (s *Store) LatestAINote(projectID, kind string) (AINote, bool, error) {
	var (
		n       AINote
		payload string
		created string
	)
	err := s.db.QueryRow(`
		select kind, model, input_hash, prompt_tokens, completion_tokens, payload, created_at
		from ai_notes where project_id = ? and kind = ?
		order by created_at desc, rowid desc limit 1`, projectID, kind).
		Scan(&n.Kind, &n.Model, &n.InputHash, &n.PromptTokens, &n.CompletionTokens, &payload, &created)
	if err == sql.ErrNoRows {
		return AINote{}, false, nil
	}
	if err != nil {
		return AINote{}, false, err
	}
	n.Payload = []byte(payload)
	n.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return n, true, nil
}

// AppendEvent records something that happened to a project.
func (s *Store) AppendEvent(projectID, kind, detail string) error {
	_, err := s.db.Exec(
		`insert into timeline (project_id, at, kind, detail) values (?, ?, ?, ?)`,
		projectID, time.Now().UTC().Format(time.RFC3339), kind, detail,
	)
	return err
}

// Events returns the most recent timeline entries.
func (s *Store) Events(projectID string, limit int) ([]Event, error) {
	rows, err := s.db.Query(
		`select at, kind, detail from timeline where project_id = ? order by id desc limit ?`,
		projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Event
	for rows.Next() {
		var at string
		var e Event
		if err := rows.Scan(&at, &e.Kind, &e.Detail); err != nil {
			return nil, err
		}
		e.At, _ = time.Parse(time.RFC3339, at)
		out = append(out, e)
	}
	return out, rows.Err()
}

func shortID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
