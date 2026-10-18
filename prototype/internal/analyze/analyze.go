// Package analyze extracts evidence from a repository using ordinary code.
//
// Nothing here calls a model. The point is to reduce a codebase to a small,
// structured summary with a stated reason for each conclusion, so later stages
// reason over evidence rather than over source files. That keeps analysis cheap,
// reproducible and testable, and it means the only thing that could ever leave
// the machine is this summary — never source code.
package analyze

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bredwood/architectureos-prototype/internal/model"
)

// skipDirs are never walked. Vendored code and build output say nothing about
// how an application is designed, and they dominate the file count.
var skipDirs = map[string]bool{
	"node_modules": true, ".git": true, "vendor": true, "dist": true, "build": true,
	".next": true, "target": true, "__pycache__": true, ".venv": true, "venv": true,
	".terraform": true, "coverage": true, ".idea": true, ".vscode": true, "out": true,
}

// signal is the capability a dependency implies. This is reference data — a
// dictionary of what libraries mean — not a design.
type signal struct {
	datastore  string
	messaging  string
	thirdParty string
}

var dependencySignals = map[string]signal{
	"pg":             {datastore: "postgresql"},
	"postgres":       {datastore: "postgresql"},
	"postgresql":     {datastore: "postgresql"},
	"prisma":         {datastore: "postgresql"},
	"psycopg2":       {datastore: "postgresql"},
	"psycopg":        {datastore: "postgresql"},
	"sequelize":      {datastore: "relational"},
	"sqlalchemy":     {datastore: "relational"},
	"django":         {datastore: "relational"},
	"gorm.io/gorm":   {datastore: "relational"},
	"mysql":          {datastore: "mysql"},
	"mysql2":         {datastore: "mysql"},
	"mongoose":       {datastore: "document"},
	"mongodb":        {datastore: "document"},
	"redis":          {datastore: "cache"},
	"ioredis":        {datastore: "cache"},
	"amqplib":        {messaging: "queue"},
	"bullmq":         {messaging: "queue"},
	"celery":         {messaging: "queue"},
	"boto3":          {messaging: "queue"},
	"kafkajs":        {messaging: "streaming"},
	"stripe":         {thirdParty: "stripe"},
	"twilio":         {thirdParty: "twilio"},
	"@sendgrid/mail": {thirdParty: "sendgrid"},
	"nodemailer":     {thirdParty: "smtp"},
	"openai":         {thirdParty: "openai"},
	"anthropic":      {thirdParty: "anthropic"},
	"axios":          {thirdParty: "http"},
	"requests":       {thirdParty: "http"},
	"auth0":          {thirdParty: "auth0"},
}

var manifestLanguages = map[string]string{
	"package.json":     "node",
	"go.mod":           "go",
	"requirements.txt": "python",
	"pyproject.toml":   "python",
	"Pipfile":          "python",
	"Gemfile":          "ruby",
	"composer.json":    "php",
	"pom.xml":          "java",
	"build.gradle":     "java",
	"Cargo.toml":       "rust",
	"mix.exs":          "elixir",
}

var (
	exposedPort   = regexp.MustCompile(`(?im)^\s*EXPOSE\s+(\d+)`)
	dockerFrom    = regexp.MustCompile(`(?im)^\s*FROM\s+([^\s]+)`)
	envKey        = regexp.MustCompile(`(?m)^\s*(?:export\s+)?([A-Z][A-Z0-9_]{2,})=`)
	tfFile        = regexp.MustCompile(`\.tf$`)
	composeTarget = regexp.MustCompile(`(?m)^\s{2}([a-z0-9_.-]+):\s*$`)
)

// Analyze walks a repository and returns its evidence.
func Analyze(root string) (model.Evidence, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return model.Evidence{}, err
	}

	info, err := os.Stat(abs)
	if err != nil {
		return model.Evidence{}, fmt.Errorf("repository %s: %w", root, err)
	}
	if !info.IsDir() {
		return model.Evidence{}, fmt.Errorf("repository %s is not a directory", root)
	}

	ev := model.Evidence{
		Repo:      filepath.Base(abs),
		Root:      abs,
		ScannedAt: time.Now().UTC(),
	}
	basis := func(reason string) { ev.Signals = append(ev.Signals, reason) }

	datastores, messaging, thirdParty := newSet(), newSet(), newSet()
	configKeys, iac, languages, manifests := newSet(), newSet(), newSet(), newSet()
	services := map[string]model.Service{}

	walkErr := filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // an unreadable entry must not abort the whole scan
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}

		rel, relErr := filepath.Rel(abs, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		name := d.Name()
		lower := strings.ToLower(name)

		if lang, ok := manifestLanguages[name]; ok {
			languages.add(lang)
			manifests.add(rel)
			collectDependencies(path, name, rel, datastores, messaging, thirdParty, basis)
		}

		switch {
		case lower == "dockerfile" || strings.HasPrefix(lower, "dockerfile."):
			manifests.add(rel)
			collectDockerfile(path, rel, services, basis)

		case lower == "docker-compose.yml" || lower == "docker-compose.yaml" ||
			lower == "compose.yml" || lower == "compose.yaml":
			manifests.add(rel)
			collectCompose(path, rel, services, basis)

		case strings.HasPrefix(lower, ".env") && (strings.Contains(lower, "example") ||
			strings.Contains(lower, "sample") || strings.Contains(lower, "template")):
			manifests.add(rel)
			collectEnvKeys(path, rel, configKeys, basis)

		case tfFile.MatchString(name):
			iac.add(rel)
		}

		return nil
	})
	if walkErr != nil {
		return model.Evidence{}, walkErr
	}

	// A repository with no container definition is still deployable. A root
	// index.html with no server to run is a static site; anything else is treated
	// as a single deployable unit, which is what an operator would do by hand.
	if len(services) == 0 {
		if _, statErr := os.Stat(filepath.Join(abs, "index.html")); statErr == nil {
			basis(fmt.Sprintf("%s has a root index.html and no container definition, so it is treated as a static site", ev.Repo))
			services[ev.Repo] = model.Service{Name: ev.Repo, Kind: "static_site"}
		} else {
			basis(fmt.Sprintf("no Dockerfile or compose file in %s, so the repository is treated as a single deployable unit", ev.Repo))
			services[ev.Repo] = model.Service{Name: ev.Repo, Kind: "http_api"}
		}
	}

	for _, s := range services {
		s.Repo = ev.Repo
		ev.Services = append(ev.Services, s)
	}
	sort.Slice(ev.Services, func(i, j int) bool { return ev.Services[i].Name < ev.Services[j].Name })

	ev.Languages = languages.sorted()
	ev.Manifests = manifests.sorted()
	ev.Datastores = datastores.sorted()
	ev.Messaging = messaging.sorted()
	ev.ThirdParty = thirdParty.sorted()
	ev.ConfigKeys = configKeys.sorted()
	ev.ExistingIaC = iac.sorted()

	if len(ev.ExistingIaC) > 0 {
		basis(fmt.Sprintf("found existing infrastructure as code: %s", strings.Join(ev.ExistingIaC, ", ")))
	}

	return ev, nil
}

func collectDependencies(path, name, rel string, datastores, messaging, thirdParty *set, basis func(string)) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}

	var deps []string

	if name == "package.json" {
		var pkg struct {
			Dependencies    map[string]string `json:"dependencies"`
			DevDependencies map[string]string `json:"devDependencies"`
		}
		if err := json.Unmarshal(data, &pkg); err != nil {
			return
		}
		for k := range pkg.Dependencies {
			deps = append(deps, k)
		}
		for k := range pkg.DevDependencies {
			deps = append(deps, k)
		}
	} else {
		// requirements.txt, go.mod, Gemfile and friends: scan for known names.
		text := string(data)
		for key := range dependencySignals {
			if strings.Contains(text, key) {
				deps = append(deps, key)
			}
		}
	}

	for _, dep := range deps {
		sig, ok := dependencySignals[dep]
		if !ok {
			continue
		}
		switch {
		case sig.datastore != "":
			if datastores.add(sig.datastore) {
				basis(fmt.Sprintf("%s depends on %s, which implies a %s datastore", rel, dep, sig.datastore))
			}
		case sig.messaging != "":
			if messaging.add(sig.messaging) {
				basis(fmt.Sprintf("%s depends on %s, which implies %s messaging", rel, dep, sig.messaging))
			}
		case sig.thirdParty != "":
			if thirdParty.add(sig.thirdParty) {
				basis(fmt.Sprintf("%s uses the %s client", rel, sig.thirdParty))
			}
		}
	}
}

func collectDockerfile(path, rel string, services map[string]model.Service, basis func(string)) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	text := string(data)

	dir := filepath.Dir(rel)
	name := filepath.Base(dir)
	if name == "." || name == "/" || name == "" {
		name = "app"
	}

	svc := services[name]
	svc.Name = name
	if svc.Kind == "" {
		svc.Kind = "http_api"
	}
	if m := dockerFrom.FindStringSubmatch(text); len(m) > 1 {
		svc.Runtime = m[1]
	}
	if m := exposedPort.FindStringSubmatch(text); len(m) > 1 {
		if port, convErr := strconv.Atoi(m[1]); convErr == nil {
			svc.Port = port
		}
	}

	services[name] = svc
	basis(fmt.Sprintf("%s defines deployable unit %q", rel, name))
}

func collectCompose(path, rel string, services map[string]model.Service, basis func(string)) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}

	// Deliberately shallow: the prototype needs the unit names, not a full YAML
	// parse. A production implementation would decode the document properly.
	for _, m := range composeTarget.FindAllStringSubmatch(string(data), -1) {
		name := m[1]
		switch name {
		case "version", "services", "volumes", "networks", "secrets", "configs":
			continue
		}
		svc := services[name]
		svc.Name = name
		if svc.Kind == "" {
			svc.Kind = "http_api"
		}
		services[name] = svc
	}

	if len(services) > 0 {
		basis(fmt.Sprintf("%s declares multiple services, so the repository is multi-service", rel))
	}
}

func collectEnvKeys(path, rel string, keys *set, basis func(string)) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	before := keys.len()
	for _, m := range envKey.FindAllStringSubmatch(string(data), -1) {
		keys.add(m[1])
	}
	if added := keys.len() - before; added > 0 {
		basis(fmt.Sprintf("%s lists %d configuration keys, which become secrets-manager entries", rel, added))
	}
}

// set is a small ordered string set so evidence output is stable across runs.
type set struct {
	items map[string]bool
}

func newSet() *set { return &set{items: map[string]bool{}} }

func (s *set) add(v string) bool {
	if v == "" || s.items[v] {
		return false
	}
	s.items[v] = true
	return true
}

func (s *set) len() int { return len(s.items) }

func (s *set) sorted() []string {
	out := make([]string, 0, len(s.items))
	for k := range s.items {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
