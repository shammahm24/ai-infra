# ArchitectureOS — MVP prototype plan

Status: **design agreed, not started.** This document is the plan of record for the
first build.

The prototype exists to put the workflow in front of a technical buyer. It is a
demonstration, not the product. It should be honest about that, and it should
never fail in front of an audience.

---

## 1. Scope

One flow: point at a codebase, get a designed, costed, deployable architecture.

Four artifacts:

1. **Understanding** — what the application is, derived from its repositories
2. **Designs** — up to three options, with tradeoffs, cost and a diagram
3. **Terraform** — provider-correct HCL for the selected design
4. **Deploy runbook** — ordered CLI commands, each with a verification step

The runbook is the endpoint. The demo must not stop at "here is some Terraform";
it stops at "here is exactly what you would run, in what order, and how you would
know each stage worked."

### v1 explicitly does not

- execute anything (no `terraform apply`, no cloud API calls)
- require AWS or GCP credentials
- stand up a test environment
- support monorepo-only assumptions — a project may hold **several repositories**

Cloud access is **shown but not used** — see §12.

---

## 2. The Project is the central entity

Everything hangs off a project. This is the product's core noun and the
prototype's core data structure.

```
Project
├── repositories[]        one or more, analysed independently
│   ├── source            local path (mounted read-only) or public git URL
│   ├── evidence          deterministic extraction result
│   └── analysed_at
├── requirements          latest synthesis of all repositories
├── designs[]             up to three, with tradeoffs, cost, diagram spec
│   ├── selected?
│   └── artifacts         Terraform files, runbook steps
└── timeline[]            tracking events (later)
```

Multiple repositories are first-class because most teams are not monorepo. Two
repos that deploy together must be designed together, and the analysis has to
reason across both — a frontend repo calling an API defined in a sibling repo is
the normal case, not the exception.

---

## 3. Input: designing from a codebase

The entry point is **repositories, not a questionnaire**. The questionnaire
survives only as the gap-filling step.

### Where repositories come from

| Source | Demo value |
| --- | --- |
| **Local path, mounted read-only** | Best demo. Mount real repos and the analysis is genuinely real. `-v ~/code/checkout:/repos/checkout:ro` |
| Public git URL | Convenient, no mounting, works for public repos |

Read-only is deliberate and doubles as a trust statement: we read the code, we
never write to it.

### The Analyze stage: deterministic evidence first

Do not start with an LLM reading files. Extract evidence with ordinary code —
it is fast, free, and reproducible:

| Signal | Source files | Yields |
| --- | --- | --- |
| Runtime and language | `package.json`, `go.mod`, `requirements.txt`, `pyproject.toml`, `pom.xml`, `Gemfile`, `Cargo.toml` | runtime, version |
| Service shape | `Dockerfile`, `docker-compose.yml` (`services`, `ports`, `depends_on`) | deployable units, exposed ports |
| Orchestration | k8s manifests, Helm charts | workloads, replicas |
| Existing IaC | `*.tf`, `cdk.json`, `Pulumi.yaml`, `serverless.yml` | feeds the "existing infrastructure" path |
| Configuration surface | `.env.example`, `.env.sample`, `config/*` | required secrets — ties directly to the secrets-manager story |
| Data stores | `pg`, `mysql2`, `prisma`, `sqlalchemy`, `gorm` | relational; `redis`/`ioredis` → cache; `mongodb`, `mongoose` → document |
| Messaging | `amqplib`, `kafkajs`, `celery`, `boto3` SQS/SNS | queue, pub/sub |
| Third parties | `stripe`, `twilio`, `sendgrid` | external services |
| Repo topology | directory layout across repos | monorepo vs multi-service |

That produces an **Evidence** object. **Then** the LLM turns evidence into
Requirements, fills gaps with judgement, and emits the clarifying questions it
could not answer from the code. That is the product's original "understand your
application and ask what you cannot infer" step, and it is far cheaper and more
accurate than handing files to a model.

**Trust flag.** Sending source code to a third-party model is a question a CTO
will ask. Mitigation: send the derived *Evidence summary*, never source files.
Worth stating explicitly in the UI and in any partner conversation.

---

## 4. Architecture

One Go binary, plus Docker Compose so the whole thing runs locally.

```
browser ──► Go (net/http + html/template)
              ├──► LLM API         (design decisions only)
              ├──► SQLite          (projects; decision §15)
              └──► Python sidecar  (optional, RAG only — §5)

/repos (read-only mount) ──► Analyze (deterministic) ──► Evidence
```

### Why Go

- **Terraform is Go.** `hashicorp/hcl/v2` gives `hclwrite` to emit HCL and
  `hclparse` to verify it parses. We can say generated Terraform is parsed before
  display, without installing Terraform.
- **`go:embed`** bakes icons, templates and prompts into the binary.
- **`html/template` + `net/http`** is enough for a no-build single app.

No npm and no bundler. CSS comes from the **Tailwind standalone CLI** — a single
binary — compiling the existing tokens from the marketing site, so the prototype
matches the product's look.

### Local Docker

The MVP's own infrastructure is a Compose file. Cloud infrastructure is entirely
out of scope for now.

```yaml
services:
  app:                               # Go binary, :8080
    build: .
    ports: ["8080:8080"]
    volumes:
      - ./testdata:/repos:ro         # fixture repos; mount your own instead
      - archdata:/data               # SQLite lives here, survives restarts
    environment:
      REPOS_DIR: /repos
      DB_PATH: /data/architectureos.db
      LLM_API_KEY: ${LLM_API_KEY}
volumes:
  archdata:
```

`docker compose up`, open `localhost:8080`, done. Repos land in `./repos/`
(gitignored) or via extra read-only mounts; the demo ships with `testdata/` so it
shows a real design out of the box. The Python sidecar (below) is added later,
behind a `rag` profile, and never runs in v1.

---

## 5. Python, later, for RAG only

There is no RAG in v1. When it arrives, Python joins as a **sidecar behind a JSON
contract**, never in-process:

| Option | Use when |
| --- | --- |
| Subprocess (`python -m ...`, JSON on stdin/stdout) | Calling hosted APIs; no warm state |
| **HTTP sidecar (FastAPI on localhost)** | Local embedding models or heavy libraries that must stay warm |

Prefer the sidecar for anything model-backed — loading a model per call destroys
latency. Two rules, because these become separate services later:

- **JSON in, JSON out, one responsibility.** No shared process state, no shared
  database.
- **Optional at runtime.** If the sidecar is down, the flow still completes. RAG
  is an enhancement, never on the critical path.

Built as a real interface now, that boundary *becomes* the future service
boundary rather than something later torn out.

---

## 6. Pipeline, and who does what

**The LLM makes decisions. Code renders artifacts.** This is the central rule.

| Stage | Owner today | Target |
| --- | --- | --- |
| Repository analysis → Evidence | Code | Code |
| Requirements + open questions | Code (rules), refined by LLM | LLM |
| Design synthesis | LLM proposes, validated to the catalog (tier policy only when AI is off) | LLM, catalog-constrained |
| Recommend a design | Folded into the design proposal, or a separate call | LLM |
| Diagram layout | Code | Code |
| Terraform HCL | Code | Code |
| Deploy runbook | Code | Code |
| Cost arithmetic | Code | Code |

Free-form HCL or SVG from a model is where credibility dies: an architect spots
invalid Terraform in seconds and a tangled diagram immediately. Constraining the
model to a small typed spec makes every run presentable, and cuts latency and
tokens.

---

## 7. Data contracts

Small, typed, versioned. The only things that cross boundaries.

```jsonc
// Project — the central entity
{
  "id": "prj_...",
  "name": "checkout",
  "created_at": "...",
  "repositories": [
    { "id": "repo_...", "name": "checkout-api", "source": "local:/repos/checkout-api" },
    { "id": "repo_...", "name": "checkout-web", "source": "git:https://github.com/acme/checkout-web" }
  ]
}
```

```jsonc
// Evidence — deterministic per repository, no LLM involved
{
  "repo": "checkout-api",
  "language": { "name": "node", "version": "20" },
  "manifests": ["package.json", "Dockerfile"],
  "deployable_units": [ { "name": "api", "port": 3000, "kind": "http" } ],
  "signals": {
    "datastores": ["postgresql", "redis"],
    "messaging": ["sqs"],
    "third_party": ["stripe"],
    "config_keys": ["DATABASE_URL", "STRIPE_SECRET_KEY"]
  },
  "existing_iac": { "terraform": ["infra/*.tf"] },
  "topology": "multi_service"
}
```

```jsonc
// Requirements — LLM output, schema-validated, cross-repo
{
  "app": "checkout",
  "workload": "http_api",              // http_api | worker | static_site | batch
  "peak_rps": 100,
  "data_class": "pii",                 // none | pii | regulated
  "availability": "99.9",
  "regions": ["eu-west-1"],
  "budget_usd_month": 2000,
  "components": [
    { "name": "api",    "repo": "checkout-api", "kind": "http_api",       "stateful": true },
    { "name": "web",    "repo": "checkout-web", "kind": "static_site",    "stateful": false },
    { "name": "worker", "repo": "checkout-api", "kind": "queue_consumer", "stateful": false }
  ],
  "open_questions": ["Expected peak traffic?", "Is PII stored at rest?"]
}
```

```jsonc
// Design — LLM output, catalog-constrained
{
  "id": "B",
  "name": "Multi-AZ managed",
  "provider": "aws",
  "summary": "Managed containers across two AZs with a managed database.",
  "resources": [
    {
      "id": "api-svc",
      "type": "compute.container_service",   // key into icon_map.json
      "label": "api",
      "spec": { "cpu": 1, "memory_gb": 2, "replicas": 3 },
      "cost_usd_month": 120
    }
  ],
  "connections": [ { "from": "api-svc", "to": "api-db" } ],
  "tradeoffs": { "pros": ["survives an AZ failure"], "cons": ["2x baseline data cost"] },
  "lock_in": ["Aurora"],
  "cost": { "total_usd_month": 1840, "lines": [ { "label": "RDS", "amount": 540 } ] }
}
```

```jsonc
// DeployStep — generated by rules over the resource graph
{
  "order": 3,
  "title": "Data layer",
  "purpose": "Create the managed database before anything connects to it.",
  "commands": ["terraform apply -target=module.data -auto-approve"],
  "verify":   ["aws rds describe-db-instances --query 'DBInstances[].DBInstanceStatus'"],
  "expect":   "every instance returns available",
  "rollback": "terraform destroy -target=module.data"
}
```

`type` is the join key into `icon_map.json`, and that entry's `layer` drives both
the diagram layout and the runbook ordering. One field, three uses.

---

## 8. Naming conventions

Cloud vocabulary differs per provider, so the UI is deliberately provider-neutral.

- **Primary text is the generic capability** — "Managed container service",
  "Managed Kubernetes", "Object storage". These come from `label` in
  `icon_map.json`.
- **Subtext is the provider's name** — "ECS", "EKS", "S3". These come from
  `providers[<provider>].name`.
- **No icon means show the name.** When `icon` is null there is no suitable icon
  and the node renders as a plain bordered box with its label. Never substitute a
  different service's icon to fill the space.
- Icons marked `provisionalIcon` are category-level stand-ins (currently GCP
  only). Set them to null to fall back to text, which is the more honest option.

The same design therefore reads correctly rendered for AWS, GCP or Azure, and a
design can mix providers without the labels contradicting each other.

---

## 9. Outputs

### Diagram

Server-rendered SVG, inlined into the page. Not Mermaid, not force-directed.

Cloud reference diagrams are conventionally **layered** — edge → compute → data →
messaging → platform — so assign each resource its `layer`, order within layers,
and place in columns. Simpler than a layout engine and more credible, because
layering is what the genre already looks like.

Icons at 48–64px with the generic label beneath and the provider name as subtext.

### Terraform

Go templates emitting HCL, then `hclwrite.Format`, then `hclparse` to confirm it
parses. Surface that last fact in the UI — a one-line claim with real teeth.

### Deploy runbook

Generated by **rules over the dependency graph**, grouped by layer and ordered by
dependency: network → data → compute → edge. Each step carries a command, a
verification command, the expected result, and a rollback.

No test environment in v1, but leave the seam: the format supports a verification
stage per layer, which is exactly where test environments will slot in.

> **Open decision.** Staged applies imply `terraform -target`. Terraform's own
> guidance discourages routine `-target` use; for staged bootstrapping it is the
> honest representation of "bring up the network, verify, then the data layer."
> Confirm how to present it so it does not read as naive.

### Cost

A hardcoded price table for the ~33 catalog types, single region, no pricing API.
Labelled *"list price, one region, not a quote"* — the same discipline the
website already uses.

---

## 10. Icons

`all_icons/` holds the official sets. `icon_map.json` (v2) maps a canonical
capability to a per-provider `{ icon, name, provisionalIcon? }`.

| Provider | Files | Organisation |
| --- | --- | --- |
| AWS | 311 SVG | `<Category>/<Service-Name>.svg`, clean names |
| Azure | 714 SVG | `<category>/<number>-icon-service-<Name>.svg`, numeric prefixes |
| GCP | **26 SVG** | Category-level only — `<Category>/SVG/<Category>-512-color.svg` |

**GCP needs action.** Only category icons are present, so Cloud Run, GKE and
Compute Engine would all render as the same "Compute" icon. Either download the
per-product set, or accept the provisional category icons — every GCP path is
flagged `provisionalIcon` so this is a one-line change either way.

**Embedding note.** `go:embed` cannot reach outside the module directory, so
`all_icons/` must live inside the Go app (or be copied there at build time).
`icon_map.json` has a `base` field so that move is a one-line change.

Icons are licensed for use in diagrams depicting the respective provider's
services. They must not be used as ArchitectureOS branding, and the licence files
and a pinned version should stay in the repo.

---

## 11. Cloud access — shown, not used

v1 never asks for credentials, but must signal that it will. A locked panel,
positioned where the connection would be made:

- read-only to begin; write access scoped per capability and revocable
- the runbook is displayed as commands *the user* would run with their own
  credentials, which is exactly what the panel would eventually automate
- a "Coming next" marker, not a disabled-looking form

Visible intent, deliberately placed rather than absent.

---

## 12. Demo resilience

Prototype fragility in front of a buyer is the main delivery risk.

- **Cache everything.** Ship three or four canned projects with cached evidence
  and design outputs. If the network or provider is slow, switch and continue.
  Nobody in the room notices.
- **Stream the clarifying questions** so something is visibly happening during a
  slow call. A twenty-second silent wait is fatal.
- **Keep the LLM off the critical path** for artifacts (§6). If the model fails,
  the renderers still produce a diagram, HCL and a runbook from a cached spec.
- **Instant reset.** A visible "Start over" matters more than persistence in a
  demo.
- **Seeded repos.** Keep two or three sample repositories in `./repos/` so the
  demo does not depend on the presenter's laptop checkout.

---

## 13. Proposed layout

```
prototype/
  main.go                 http server, -render mode, template wiring
  internal/
    model/                shared vocabulary (Evidence, Requirement, Design, Resource)
    analyze/              repo → Evidence (deterministic extraction)
    synth/                Evidence → Requirements → designs (tiers.json)
    pipeline/             composed flow: connect, refresh, render
    store/                SQLite persistence (+ schema)
    catalog/              price + deploy-stage metadata (catalog.json)
    diagram/              Design → layered SVG
    tfgen/                Design → HCL (+ hclparse validation)
    runbook/              Design → ordered deploy steps
    icons/                icon_map lookup + embedded SVG loading
    web/                  routes, view models, signals, page rendering
  assets/
    icons/{aws,gcp,azure}/    (moved from all_icons/)
    icon_map.json
  templates/              layout shell, partials, home and project pages
  testdata/               fixture repositories (tests + demo)
  repos/                  read-only mounts (gitignored, alternative to testdata)
  docker-compose.yml
  Dockerfile
```

---

## 14. Build order

1. **Compose + renderer, no AI.** ✅ `docker compose up` serves a design rendered as
   a layered SVG with real icons, plus HCL and a runbook. This is the entire demo's
   value; if the diagram does not look credible, nothing downstream matters, and it
   is the cheapest part to iterate.
2. **Analyze.** ✅ Point at a local repo, produce real `Evidence`. Deterministic, so
   it is testable without any model. Designs are synthesised from that evidence —
   there is no hardcoded design anywhere in the pipeline.
3. **Requirements from evidence.** LLM synthesis plus clarifying questions,
   schema-validated.
4. **The three-design flow and the runbook view.** ✅ Server-rendered templates,
   plain forms and redirects — no build step, no HTMX. Projects have two phases:
   a discovery stepper and an implementation console (§16).
5. **Polish and resilience.** Canned projects, streaming, start-over.

### Stretch

Read a public GitHub URL via the API instead of a local mount, so a demo can start
from any public repository.

---

## 15. Open decisions

1. **Persistence — decided: SQLite.** A Project that holds designs, infra code and
   tracking implies state, so "no need to save" was superseded. For this stage
   SQLite wins: one file, no service to run, and a schema shaped so that swapping
   the driver for Postgres later is a driver change, not a rewrite. Revisit when
   history/tracking needs outgrow a single writer.
2. **GCP icons** — download the per-product set, or keep provisional category icons.
3. **`-target` staging** — how to present staged applies credibly (§9).
4. **Designs side by side — decided.** The Designs tab states a **Recommendations**
   heading and then one horizontal sub-tab per design. Each sub-tab opens that
   design's own panel — architecture diagram, cost and tradeoffs — in point form.
   The model's pick (marked ★), else the selected design, else the first option,
   opens by default. Infra code is generated *after* a design is chosen, so it
   lives on the Infra code tab rather than here.
5. **Throwaway or seed?** If this becomes the product, the structure should be
   chosen for the long term rather than for demo speed.
6. **Which LLM provider and model**, and whether the demo calls it live or runs
   only against cached outputs. Live plus cached fallbacks is the better answer.

---

## 16. Application shell and phases

Two phases, because choosing an architecture and running one are different jobs.
The phase is stored on the project (`discovery` → `implementation`).

**Discovery** — a guided stepper whose steps are confirmed one at a time rather
than ticked eagerly. Connecting a repository marks only that step done:

1. Connect repositories — analyses and derives requirements only. Free, no model.
2. Analysis — read the evidence; **confirmed explicitly** ("Looks right — continue").
3. Requirements — the constraints (budget, daily active users) and the open
   questions as text boxes. Saving the answers marks the step done.
4. Choose a design — generated when the constraints are saved; Recommendations
   sub-tabs (§15.4).
5. Run the deployment — the infra code and the deploy steps as a checklist. The
   steps are collapsed (open one for its commands) and their ticks persist from the
   last run; changing the code clears them.

Steps collapse and tick off as each completes. Steps 2 and 3 are deliberately
explicit, so neither is skipped past before the user has read the analysis and
answered the questions. **Build** unlocks only when a design is selected *and*
every deploy step is ticked; building moves the project to implementation.

**Implementation** — a tabbed console, monitoring first:

| Tab | Shows |
| --- | --- |
| Monitoring | Signals as coloured bullets (pros = healthy, cons = attention), the resource inventory with a price per resource and a total, and the diagram. Nodes are clickable (a detail modal) and carry a green/red health dot. |
| Infra code | The selected design's generated HCL as a read-only view, editable on demand; a change resets the deploy steps below. Each step is collapsed and ticked from the last run |
| Repositories | Connected repositories and their evidence |
| Analysis & requirements | Components, workload, the constraints and the questions as text boxes |
| Designs | Recommendations heading plus a sub-tab per design (architecture, cost, tradeoffs); the sub-tabs switch in place so the page does not reload; AI assessment panel (§17) when enabled |

Routes (Go 1.22 mux patterns):

```
GET  /                          projects list + signals
POST /projects                  create
GET  /projects/{id}             phase-aware page (?tab=, ?d=)
POST /projects/{id}/repositories connect a repository, then re-derive
POST /projects/{id}/steps        confirm the analysis or requirements step
POST /projects/{id}/answers      save answers to the open questions
POST /projects/{id}/brief        save the constraints; asks for designs
POST /projects/{id}/design       select a design
POST /projects/{id}/iac          save edited infra code; a change resets the deploy steps
POST /projects/{id}/checklist    tick off the deploy steps
POST /projects/{id}/build        discovery → implementation (needs the checklist)
POST /projects/{id}/ai           force fresh model calls (§17)
POST /projects/{id}/delete       delete the project (confirm by typing "delete")
```

Signals are derived from project state for now (repositories, selection, the
active design's tradeoffs). When real telemetry arrives it replaces the signal
source without changing the shell.

---

## 17. AI assessment and token control

Optional, gated by `AI_ENABLED` with `AI_API_KEY`, pointing at any
OpenAI-compatible chat-completions endpoint (DeepSeek by default). When off, the
deterministic output is complete on its own; when on, the model adds judgement.

The model is asked three questions, each with its own cached input hash:

1. **Requirements** (evidence only, before any design exists): refine workload,
   data class, availability and peak traffic, and ask the questions the code
   cannot answer. Each returned value is validated against a fixed set; anything
   else is dropped and the deterministic default stands.
2. **Designs** (evidence, requirements, the user's brief, and the closed
   vocabulary of capability types): propose 2–3 designs. This is the answer to
   "the tier policy does not fit my application". Every returned type must be a
   capability the platform can draw and price, ids are made unique, topology is
   wired by rule, and cost is computed from the catalog — so a model proposal is
   validated into something the renderers already understand rather than trusted
   as-is.
3. **Recommendation** (which design and why): returned with the design proposal
   when the model proposes designs, or as a separate call over the tier designs.

The user's constraints — budget and daily active users, gathered in the discovery
stepper, plus the **answers** to the open questions — are part of every question's
input, so changing either re-runs it. Daily active users drive bandwidth and
storage sizing, so they are asked for directly rather than inferred.

It never emits Terraform, SVG or resource graphs, and never prices anything. A
bad answer reduces the quality of the advice; it cannot produce something that
fails to render.

**There is no built-in fallback when AI is on.** The tier policy exists only for
the AI-off case; with AI on, the model is the sole source of designs. If it is
unavailable or proposes nothing usable, the designs are cleared, the failure is
recorded as a `design-error` event and shown on the project, and the design step
waits — a built-in approximation is never quietly substituted.

Token use is bounded, because an unbounded advisor is a liability:

| Control | How |
| --- | --- |
| One request per question per change | Each input hashed (SHA-256); an unchanged project is not re-sent. Stored in `ai_notes`, scoped by kind. |
| Explicit re-run | `POST /projects/{id}/ai` forces fresh calls |
| Capped output | `AI_MAX_TOKENS` (default 2500) per request; the design question has a floor so a long proposal is not truncated into invalid JSON |
| Capped input | Evidence compressed to the deciding fields; lists truncated; payload clipped |
| Timeout | `AI_TIMEOUT` (default 30s) per request |
| Measured | Prompt/completion tokens stored per note and shown |
| Non-fatal | A provider error is logged; the deterministic pipeline still completes |

Only the compressed evidence leaves the machine — never source files. The key is
read server-side, never logged and never sent to the browser.

Where the model slots in next: multi-cloud placement (choosing between an AWS and
a GCP design for the same application), which reuses the same bounded contract —
evidence in, typed decisions out.

---

## 18. Cost, sizing and pacing

**Cost is ours, not the model's.** Every capability carries three prices in
`catalog.json` — small, medium, large — and `catalog.Estimate` sums them at a
size. The model never returns a number that reaches the screen.

**Sizing comes from the brief.** `catalog.SizeFor` reads daily active users first,
then budget. When neither is known it uses the smallest size and sets
`Cost.Ballpark`, which the UI states plainly rather than implying precision. A
simple one-instance application lands in the tens of dollars; the previous flat
"small production footprint" figures overstated it by an order of magnitude.

**Capabilities are resolved once and cached.** `catalog.Service` joins the icon
map (label, layer) with the catalog (price, deploy stage, lock-in) into one
`Service` record, memoised per capability. The diagram, runbook, cost and the
model's vocabulary all read from that cache instead of searching two files.

**Steps are gated, not eager.** Connecting a repository analyses and derives
requirements — no model call. Saving the brief is what asks for designs. A design
must be selected before the deploy checklist appears, and every deploy step must
be ticked before Build unlocks. Each gate is an explicit user action, so no step
runs before the user has provided what it needs.
