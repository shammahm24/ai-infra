# ArchitectureOS prototype

A single Go binary that takes a set of repositories and produces, with no model
and no cloud calls:

1. a layered architecture **diagram** using the official cloud icon sets
2. **Terraform**, formatted and parse-checked before display
3. an ordered **deploy runbook**, with a verification step after each stage
4. a cost **estimate**

It is a working slice of the product: the same pipeline the real system will run —
analyse → requirements → designs → artifacts — with deterministic code standing in
for the model. Nothing is hand-authored. Change a repository and the design changes
with it.

## Run it

```bash
docker compose up          # then open http://localhost:8080
```

The demo mounts `testdata/` as a project's repository set, so the projects list
has something in it immediately. Mount your own checkouts and set `REPOS_DIR` to
use those instead.

Or without Docker:

```bash
go run . -repos ./testdata                  # serve on :8080
go run . -repo ../some/checkout             # seed from exactly one repository
go run . -repos ./testdata -render ./out    # write artifacts to ./out and exit
go test ./...
```

Useful environment variables (all have flags): `REPOS_DIR`, `DB_PATH`,
`PROJECT_NAME`, `TARGET_PROVIDER`, `TARGET_REGION`. See `.env.sample` for the AI
settings; a local `.env` is read at startup and is gitignored.

## The app

**Home** lists every project with the one or two signals that matter at a glance
("No repositories connected", "No design selected", "Live"), and creates new ones.

A project has two phases, because choosing an architecture and running one are
different jobs:

- **Discovery** — a guided stepper whose steps are confirmed one at a time rather
  than ticked eagerly: connect repositories (analyses only, no model call) →
  **Analysis**, confirmed explicitly → **Requirements**, the constraints (budget,
  **daily active users**) and the open questions as text boxes → *saving the
  constraints* asks for designs → choose one → work through the **deploy
  checklist**. **Build** only unlocks once a design is selected and every deploy
  step is ticked.
- **Implementation** — a console with tabs on a single scrollable row:
  **Monitoring**, **Infra code**, Repositories, Analysis & requirements, and
  Designs. Monitoring shows signals as coloured bullets, the resources with a
  price each and a total, and a diagram whose components each carry a health
  stripe and dot and open a detail modal on click. Infra code is a read-only view
  until you press Edit, and editing it resets the deploy steps so they are
  re-verified. Designs' sub-tabs switch in place, with no page reload.

Navigation is a collapsible sidebar (Projects, and the signed-in profile) rendered
server-side. No client framework and no build step. A project can be deleted from
its own page by typing `delete` to confirm — that removes everything attached to
it.

## The pipeline

```
repositories ──► analyze ──► Evidence ──► synth ──► designs ──► diagram / Terraform / runbook
                                │
                                └──► store (SQLite): projects, evidence, requirements,
                                     designs, artifacts, timeline
```

- **analyze** reads manifests, Dockerfiles, compose files and `.env.example`, and
  records what it found *and why* (signals). It reads dependency metadata, never
  application logic, and never calls a model.
- **synth** derives requirements from that evidence, then synthesises one design per
  tier. Evidence decides which capabilities exist; the tier only decides how much
  resilience to buy and what to add.
- **store** is SQLite, so the whole thing runs from one file with no service to run.

## Cost estimates

Cost is computed from `catalog.json`, never from the model. Every capability has
three prices — small, medium, large — and the footprint comes from the brief:
daily active users first, then budget. When neither is known the smallest size is
used and the figure is **marked as a ballpark** rather than presented as real. A
simple one-instance application lands in the tens of dollars, not hundreds.

Capabilities are resolved once and cached (`catalog.Service`), joining the icon
map's label and layer with the catalog's price, deploy stage and lock-in, so the
same lookup is not repeated across the diagram, runbook, cost and the model's
vocabulary.

## AI assessment (optional)

Off by default. With `AI_ENABLED=true` and `AI_API_KEY` set, the platform asks a
model three questions, each cached and bounded independently:

1. **Requirements** — from evidence alone, before any design exists. The model
   refines workload, data class, availability and the peak-traffic estimate, and
   asks the questions the code cannot answer. Values outside the allowed set are
   dropped, so it can inform the requirement but never move it into a state the
   pipeline cannot render.
2. **Designs** — the model proposes 2–3 designs for the application, using only
   the capability types the platform can actually draw and price, plus the brief
   (budget, daily active users) and the user's answers if they were given. Anything
   it invents is dropped, ids are made unique, and cost is computed from the
   catalog rather than trusted from the model. The topology is wired by rule, so the
   diagram and runbook are generated the same way they are for a tier design.
3. **Recommendation** — the pick and its rationale, with risks and questions. When
   the model proposes the designs this comes back in the same response; it is a
   separate question only when the designs come from the tier policy.

AI **off** means the deterministic tier policy (Lean / Balanced / Resilient). AI
**on** means the model is the only source of designs: if it is unavailable or
proposes nothing usable, the built-in policy is *not* substituted — the designs are
cleared and the failure is shown, and the design step waits for the model. Either
way it never writes Terraform, draws a diagram or prices anything; a weak answer
degrades the advice, it does not produce something that cannot be rendered.

The input is sent to any OpenAI-compatible chat-completions endpoint (DeepSeek by
default). Token use is bounded on purpose:

- **One request per question per change.** Each input is hashed; an unchanged
  project is not re-sent. A **Re-run assessment** button forces fresh calls.
- **Capped input and output.** Evidence is compressed to the fields that decide a
  design and lists are truncated; `AI_MAX_TOKENS` (default 2500) caps each reply
  and `AI_TIMEOUT` (default 30s) caps the request. The ceiling is not a target —
  you pay only for what the model writes — and the design question has a floor so
  a long proposal is not truncated into invalid JSON.
- **Measured.** Every call records prompt and completion tokens, shown next to the
  assessment.
- **Non-fatal.** If the provider is unreachable or errors, it is logged and the
  deterministic pipeline still produces designs, Terraform and runbooks.

Only the compressed evidence leaves the machine — never source files. The key
stays server-side and is never sent to the browser.

## What is real and what is illustrative

| Real | Illustrative |
| --- | --- |
| Repository analysis and the evidence it produces | The prices: single-region list figures, not quotes |
| Requirement derivation and one-design-per-tier synthesis | The Terraform resource bodies: correct in shape, not complete modules |
| The diagram layout, icons and edge routing | |
| Terraform formatting and syntax validation (`hclwrite`, `hclparse`) | |
| Runbook ordering, per-stage verification and rollback | |
| SQLite persistence of every stage | |
| The compressed evidence sent to the model | The model's prose recommendation (clearly labelled as advice) |

The generated Terraform is labelled in-file as illustrative. It parses; the test
suite checks that every cross-reference resolves; it is not a production module.

## Layout

```
main.go                     flags, seeding, -render mode
internal/model              shared vocabulary (Evidence, Requirement, Design, Resource)
internal/analyze            repository -> Evidence
internal/synth              Evidence -> Requirements -> designs (tiers.json)
internal/pipeline           the composed flow: connect, refresh, render
internal/ai                 optional model reviewer (gated, bounded, cached)
internal/store              SQLite persistence (projects, phases, selection)
internal/catalog            price and deploy-stage metadata (catalog.json)
internal/icons              icon map lookup, embedded-set validation
internal/diagram            design -> layered SVG
internal/tfgen              design -> HCL, parse-checked
internal/runbook            design -> ordered deploy steps
internal/web                routes, view models, signals, page rendering
assets/icon_map.json        capability -> per-provider icon and service name
assets/icons/               official AWS, Azure and GCP icon sets
templates/                  layout shell, partials, home and project pages
testdata/                   small fixture repositories the tests and demo use
```

## Three rules worth keeping

**Icons are referenced, never inlined.** Every icon in the official sets carries
internal `id` attributes, including gradients and clip paths. Inlining several into
one SVG collides those ids and silently paints one service with another's colours.
They are served as separate documents under `/icons/`.

**A capability with no icon shows its name.** A null icon in `icon_map.json` means
the node renders as a labelled box. It never borrows another service's artwork,
because a wrong icon is worse than none.

**Layout and deploy order are different questions.** `icon_map.json` owns `layer`
(diagram columns); `catalog.json` owns `deploy_stage` (runbook order). Network and
observability are both "platform", but one deploys first and the other last.

## Known limitations

- Terraform snippets exist for **AWS only**. GCP and Azure emit a labelled
  placeholder; they are the next increment.
- GCP icons are category-level stand-ins, flagged `provisionalIcon` in the map.
  Per-service icons need downloading, or set them to null to fall back to text.
- Requirements and design prose are derived by rules, not by a model yet. The model
  slots in where the rules run out (see `docs/MVP_Plan.md` §6) — it does not replace
  the pipeline.
- The diagram uses a uniform column grid. A cross-cutting platform band (network,
  identity, observability behind the main flow) is a refinement, not a rewrite.

See `docs/MVP_Plan.md` for the full plan.
