package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// TestMigratesOlderDatabase pins that a database written before the ai_notes
// kind column and projects.phase existed still opens, and can be used.
func TestMigratesOlderDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")

	// The schema as an earlier version left it.
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open raw: %v", err)
	}
	for _, ddl := range []string{
		`create table projects (id text primary key, name text not null unique, created_at text not null)`,
		`create table ai_notes (
			id text primary key, project_id text not null, model text not null, input_hash text not null,
			prompt_tokens integer not null default 0, completion_tokens integer not null default 0,
			payload text not null, created_at text not null)`,
		`insert into projects (id, name, created_at) values ('p1', 'legacy', '2026-01-01T00:00:00Z')`,
	} {
		if _, err := db.Exec(ddl); err != nil {
			t.Fatalf("seeding old schema: %v", err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open on an older database: %v", err)
	}
	defer st.Close()

	p, ok, err := st.Project("p1")
	if err != nil || !ok {
		t.Fatalf("Project: ok=%t err=%v", ok, err)
	}
	if p.Phase != "discovery" {
		t.Errorf("phase = %q, want the default discovery", p.Phase)
	}

	note := AINote{Kind: "requirements", Model: "m", InputHash: "h", Payload: []byte(`{"workload":"worker"}`)}
	if err := st.SaveAINote("p1", note); err != nil {
		t.Fatalf("SaveAINote after migration: %v", err)
	}
	got, ok, err := st.LatestAINote("p1", "requirements")
	if err != nil || !ok {
		t.Fatalf("LatestAINote: ok=%t err=%v", ok, err)
	}
	if string(got.Payload) != `{"workload":"worker"}` {
		t.Errorf("payload = %s, want it unchanged", got.Payload)
	}
}
