// ArchitectureOS prototype.
//
// One binary: a web app that turns repositories into an architecture design and
// the artifacts to build it. The pipeline runs locally and deterministically —
// no model and no cloud calls are involved yet.
//
//	docker compose up                         then open http://localhost:8080
//	go run . -repos ./testdata
//	go run . -repos ./testdata -render ./out  write artifacts to disk and exit
package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bredwood/architectureos-prototype/internal/ai"
	"github.com/bredwood/architectureos-prototype/internal/catalog"
	"github.com/bredwood/architectureos-prototype/internal/icons"
	"github.com/bredwood/architectureos-prototype/internal/pipeline"
	"github.com/bredwood/architectureos-prototype/internal/store"
	"github.com/bredwood/architectureos-prototype/internal/web"
)

//go:embed templates/*.html
var templatesFS embed.FS

func main() {
	// A local .env is read before flags so its values act as defaults. Values are
	// never logged; .env is gitignored.
	loadDotEnv(".env")

	reposDir := flag.String("repos", envOr("REPOS_DIR", "repos"), "directory whose subdirectories are analysed as repositories")
	singleRepo := flag.String("repo", "", "analyse exactly this repository instead of scanning -repos")
	dbPath := flag.String("db", envOr("DB_PATH", "architectureos.db"), "SQLite database path")
	projectName := flag.String("project", envOr("PROJECT_NAME", "checkout"), "project to seed from -repo/-repos")
	provider := flag.String("provider", envOr("TARGET_PROVIDER", "aws"), "target cloud provider")
	region := flag.String("region", envOr("TARGET_REGION", "eu-west-1"), "target region")
	reset := flag.Bool("reset", false, "delete stored projects before running")
	renderDir := flag.String("render", "", "write artifacts to this directory and exit, instead of serving")
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	iconMap, err := icons.Load()
	if err != nil {
		log.Fatalf("icons: %v", err)
	}
	for _, issue := range iconMap.Validate() {
		log.Printf("icon map problem: %s", issue)
	}

	cat, err := catalog.Load(iconMap)
	if err != nil {
		log.Fatalf("catalog: %v", err)
	}

	// The model is optional. A configuration mistake disables it rather than
	// stopping the deterministic pipeline.
	reviewer, err := ai.NewFromEnv()
	if err != nil {
		log.Printf("ai: %v — continuing without an AI assessment", err)
	}
	if reviewer != nil {
		log.Printf("ai assessment enabled: %s", reviewer.Name())
	}

	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	defer st.Close()

	if *reset {
		if err := st.Reset(); err != nil {
			log.Fatalf("reset: %v", err)
		}
		log.Print("cleared stored projects")
	}

	// Seed one project from local repositories when any were given, so a demo has
	// something to show without clicking through the whole flow first.
	roots := []string{*singleRepo}
	if *singleRepo == "" {
		roots, err = discoverRepositories(*reposDir)
		if err != nil {
			log.Fatalf("scanning %s: %v", *reposDir, err)
		}
	}
	if len(roots) > 0 {
		project, err := st.UpsertProject(*projectName)
		if err != nil {
			log.Fatalf("project: %v", err)
		}
		for _, root := range roots {
			if _, err := pipeline.Connect(st, project.ID, root); err != nil {
				log.Printf("skipping %s: %v", root, err)
			}
		}

		// Connecting prepares the project; designing is an explicit step (saving the
		// brief), so the demo behaves like the product rather than pre-empting it.
		if _, err := pipeline.Prepare(context.Background(), st, project, *provider, *region,
			pipeline.Options{Reviewer: reviewer}); err != nil {
			log.Fatalf("deriving requirements: %v", err)
		}
		log.Printf("seeded project %q from %d repository path(s)", project.Name, len(roots))
	}

	if *renderDir != "" {
		project, err := st.UpsertProject(*projectName)
		if err != nil {
			log.Fatalf("project: %v", err)
		}
		// -render is an explicit request to produce artifacts, so it designs even
		// when the server would otherwise wait for a brief.
		if _, err := pipeline.GenerateDesigns(context.Background(), st, cat, iconMap, project, *provider, *region,
			pipeline.Options{Reviewer: reviewer}); err != nil {
			log.Fatalf("generating designs: %v", err)
		}
		designs, err := st.Designs(project.ID)
		if err != nil {
			log.Fatalf("reading designs: %v", err)
		}
		if err := writeArtifacts(*renderDir, designs); err != nil {
			log.Fatalf("writing artifacts: %v", err)
		}
		fmt.Printf("wrote artifacts for %d design(s) to %s\n", len(designs), *renderDir)
		return
	}

	srv, err := web.New(st, cat, iconMap, templatesFS, web.Config{
		Provider:    *provider,
		Region:      *region,
		ProfileName: envOr("PROFILE_NAME", "Engineering lead"),
		ProfileRole: envOr("PROFILE_ROLE", "local prototype"),
		Reviewer:    reviewer,
	})
	if err != nil {
		log.Fatalf("web: %v", err)
	}

	log.Printf("ArchitectureOS prototype listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, srv.Handler()))
}

// discoverRepositories returns the immediate subdirectories of dir, each treated
// as one repository. Multi-repo is the normal case, so nothing here assumes a
// monorepo layout.
func discoverRepositories(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // an absent directory is an empty project, not a failure
		}
		return nil, err
	}

	var out []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		out = append(out, filepath.Join(dir, e.Name()))
	}
	sort.Strings(out)
	return out, nil
}

func writeArtifacts(dir string, designs []store.DesignArtifact) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	for _, d := range designs {
		base := filepath.Join(dir, "design-"+d.Design.ID)
		if err := os.WriteFile(base+".svg", []byte(d.Diagram), 0o644); err != nil {
			return err
		}
		if err := os.WriteFile(base+".tf", []byte(d.Terraform), 0o644); err != nil {
			return err
		}
		if err := os.WriteFile(base+"-runbook.md", []byte(d.Runbook), 0o644); err != nil {
			return err
		}
	}

	return nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// loadDotEnv sets variables from a KEY=VALUE file without overwriting anything
// already in the environment. A hyphen in a key is normalised to an underscore,
// because that is the convention and impossible to set from a shell otherwise.
func loadDotEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return // no .env is normal
	}

	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if key == "" {
			continue
		}

		name := strings.ReplaceAll(key, "-", "_")
		if name != key {
			log.Printf("dotenv: read %s as %s", key, name)
		}
		if _, exists := os.LookupEnv(name); !exists {
			os.Setenv(name, value)
		}
	}
}
