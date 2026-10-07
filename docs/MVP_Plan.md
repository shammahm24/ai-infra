# ArchitectureOS — MVP prototype plan

Status: **design agreed, not started.** This document captures the decisions so far
and the scope for the first build.

The prototype exists to put the workflow in front of a technical buyer. It is a
demonstration, not the product. It should be honest about that and should never
fail in front of an audience.

---

## 1. What it does

A single-page flow that takes an application description and produces four
artifacts:

1. **Requirements** — a structured spec extracted from the user's answers
2. **Designs** — up to three architecture options with tradeoffs, cost and a diagram
3. **Terraform** — provider-correct HCL for the selected design
4. **Deploy runbook** — ordered CLI commands, each with a verification step

The runbook is the endpoint. The demo must not stop at "here is some Terraform";
it stops at "here is exactly what you would run, in what order, and how you would
know each stage worked."

### v1 explicitly does not

- execute anything (no `terraform apply`, no cloud calls)
- require AWS or GCP credentials
- stand up a test environment
- persist anything (no database, no accounts, no auth)

Cloud access is **shown but not used** — see §7.

---

## 2. Architecture

One Go binary. Templates and assets embedded. Nothing else to deploy.

```
browser ──► Go (net/http + html/template) ──► LLM API (design decisions)
                    │
                    └──► deterministic renderers (diagram, HCL, runbook, cost)
```

### Why Go

- **Terraform is Go.** `hashicorp/hcl/v2` gives `hclwrite` to emit HCL and
  `hclparse` to verify it parses. We can state that generated Terraform is
  parsed before display, without installing Terraform.
- **`go:embed`** bakes the icon library, templates and prompts into the binary.
  Deployment is a file copy.
- **`html/template` + `net/http`** is sufficient for a no-build single app.

No npm, no bundler. CSS comes from the **Tailwind standalone CLI** (a single
binary) compiling the existing tokens from the marketing site, so the prototype
matches the product's look without a Node toolchain.

### Python, later, for RAG only

There is no RAG in v1. When it arrives, Python joins as a **sidecar behind a JSON
contract**, never in-process:

| Option | Use when |
| --- | --- |
| Subprocess (`python -m ...`, JSON on stdin/stdout) | Calling hosted APIs; no warm state needed |
| **HTTP sidecar (FastAPI on localhost)** | Local embedding models or heavy libraries that must stay warm |

Prefer the sidecar if the work is model-backed, because loading a model per call
destroys latency. Two rules:

- The boundary is **JSON in, JSON out, one responsibility**. No shared database,
  no shared process state.
- RAG must be **optional at runtime** — if the sidecar is down, the demo still
  runs. It is an enhancement, not a dependency.

Because these components will eventually be separate services, the boundary
should be designed as a real interface from day one rather than an escape hatch.

---

## 3. Pipeline, and who does what

**The LLM makes decisions. Code renders artifacts.** This is the central rule.

| Stage | Owner | Why |
| --- | --- | --- |
| Requirements → structured spec | LLM | Genuinely a language task |
| Reference pattern selection | LLM, constrained to a catalog | Needs judgement |
| Resource graph | LLM proposes, catalog validates | Keeps output legal |
| Diagram layout | Code | Must look deliberate every time |
| Terraform HCL | Code | Must parse, always |
| Deploy runbook | Code | Derived from the graph, not invented |
| Cost arithmetic | Code | Must be consistent |

Free-form HCL or SVG from a model is where credibility dies: an architect will
spot invalid Terraform in seconds and a tangled diagram immediately. Constraining
the model to a small typed spec makes every run presentable, and it also cuts
latency and tokens.

### Stages

1. **Requirements** — a short form, or a scripted interview, plus an LLM call that
   returns a `Requirements` object matching a fixed schema.
2. **Designs** — the LLM selects and adapts two or three entries from a curated
   catalog of reference patterns, emitting a `Design` object each.
3. **Render** — four deterministic renderers run over the chosen `Design`.

---

## 4. Data contracts

Small, typed, versioned. These are the only things that cross boundaries.

```jsonc
// Requirements — LLM output, schema-validated
{
  "app": "checkout-api",
  "workload": "http_api",              // http_api | worker | static_site | batch
  "peak_rps": 100,
  "data_class": "pii",                 // none | pii | regulated
  "availability": "99.9",
  "regions": ["eu-west-1"],
  "budget_usd_month": 2000,
  "runtime": { "language": "node", "version": "20" },
  "components": [
    { "name": "orders",  "kind": "http_api",       "stateful": true },
    { "name": "worker",  "kind": "queue_consumer", "stateful": false }
  ]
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
      "id": "orders-svc",
      "type": "compute.container_service",   // key into icon_map.json
      "label": "orders",
      "spec": { "cpu": 1, "memory_gb": 2, "replicas": 3 },
      "cost_usd_month": 120
    }
  ],
  "connections": [ { "from": "orders-svc", "to": "orders-db" } ],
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

`type` is the join key to `icon_map.json`, and its `layer` drives both the diagram
layout and the runbook ordering. One field, three uses.

---

## 5. Outputs

### Diagram

Server-rendered SVG, inlined into the page. Not Mermaid, not force-directed.

Cloud reference diagrams are conventionally **layered** — edge → compute → data →
messaging → platform — so assign each resource its `layer`, order within layers,
and place in columns. That is both simpler than a layout engine and more
credible, because layering is what the genre already looks like.

Icons at 48–64px with a label beneath. Status dots and dashed amber edges reuse
the marketing site's visual language.

### Terraform

Go templates emitting HCL, then `hclwrite.Format`, then `hclparse` to confirm it
parses. Show that last fact in the UI; it is a one-line claim with real teeth.

### Deploy runbook

Generated by **rules over the dependency graph**, grouped by layer and ordered by
dependency: network → data → compute → edge. Each step carries a command, a
verification command, the expected result, and a rollback.

No test environment in v1, but leave the seam: the runbook format supports a
verification stage per layer, which is where test environments will slot in.

> **Open decision.** Staged applies use `terraform -target`. Terraform's own
> guidance discourages routine `-target` use; for staged bootstrapping it is the
> honest representation of "bring up the network, verify, then the data layer".
> Worth confirming how we present that so it does not read as a naive pattern.

### Cost

A hardcoded price table for the ~30 catalog types, in a single region. No pricing
API. Label it *"list price, one region, not a quote"* — the same discipline the
website already uses.

---

## 6. Icons

`all_icons/` holds the official sets. `icon_map.json` maps a canonical resource
type to a per-provider path, because the three sets are organised differently:

| Provider | Files | Organisation |
| --- | --- | --- |
| AWS | 311 SVG | `<Category>/<Service-Name>.svg`, clean names |
| Azure | 714 SVG | `<category>/<number>-icon-service-<Name>.svg`, numeric prefixes |
| GCP | **26 SVG** | Category-level only — `<Category>/SVG/<Category>-512-color.svg` |

**GCP needs action.** Only category icons are present, so Cloud Run, GKE and
Compute Engine would all render as the same "Compute" icon. Either download the
per-product GCP icon set, or accept category-level icons as a deliberate
simplification. The map marks every GCP path as provisional.

**Embedding note.** `go:embed` cannot reach outside the module directory, so
`all_icons/` must live inside the Go app (or be copied there at build time).
`icon_map.json` has a `base` field so that move is a one-line change.

Icons are licensed for use in diagrams depicting the respective provider's
services. They must not be used as ArchitectureOS branding, and the licence files
and a pinned version should stay in the repo.

---

## 7. Cloud access — shown, not used

v1 never asks for credentials, but must signal that it will. A locked panel in
the flow, positioned where the connection would be made:

- read-only to begin; write access scoped per capability and revocable
- the runbook is displayed as commands *the user* would run with their own
  credentials, which is exactly what the panel would eventually automate
- a "Coming next" marker, not a disabled-looking form

This is a demonstration of intent, and it should be visibly deliberate rather
than absent.

---

## 8. Demo resilience

Prototype fragility in front of a buyer is the main delivery risk.

- **Pre-warm nothing, cache everything.** Ship three or four canned requirement
  sets with cached design outputs. If the network or provider is slow, switch
  scenarios and continue. Nobody in the room notices.
- **Stream the clarifying questions** so something is visibly happening during a
  slow call. A 20-second silent wait is fatal.
- **Keep the LLM off the critical path** for artifacts — see §3. If the model
  fails entirely, the renderers still produce a diagram, HCL and a runbook from a
  cached spec.
- **No database.** In-memory state keyed by a cookie, plus a visible "Start over".
  Instant reset matters more than persistence in a demo.

---

## 9. Proposed layout

```
prototype/
  main.go                 http server, routes, session state
  internal/
    requirements/         form → LLM → Requirements
    design/               catalog + LLM → Design[]
    diagram/              Design → layered SVG
    terraform/            Design → HCL (+ hclparse validation)
    runbook/              Design → DeployStep[] (+ verification commands)
    cost/                 price table → estimate
    icons/                icon_map lookup + embedded SVG loading
  assets/
    icons/{aws,gcp,azure}/    (moved from all_icons/)
    icon_map.json
  templates/              html/template pages
  catalog.json            resource types, layers, prices
  scenarios/              canned requirements + cached designs
```

---

## 10. Build order

1. **Renderer first, no AI.** One hardcoded `Design` → layered SVG with real
   icons, plus HCL and a runbook. This is the entire demo's value; if the diagram
   does not look credible, nothing downstream matters. Cheapest part to iterate.
2. **LLM for requirements → spec.** Schema-validated output.
3. **The three-design flow and the runbook view.** Server-rendered templates plus
   HTMX for partial updates — no build step.
4. **Polish and resilience.** Canned scenarios, streaming, start-over.

### Stretch

Paste a public GitHub repo URL, read the file list and `package.json` through the
API, and seed the requirements from it. Roughly thirty lines, and it makes the
"understand" step look real without cloning anything.

---

## 11. Open decisions

1. **Throwaway or seed?** If this prototype becomes the product, the language and
   structure should be chosen for the long term rather than for demo speed. This
   affects more than Go vs Python.
2. **GCP icons** — download the per-product set, or accept category icons.
3. **`-target` staging** — how to present staged applies credibly (§5).
4. **Three designs side by side** renders three tiny diagrams. Proposal: one large
   diagram with the comparison in a table, thumbnails to switch. Confirm.
5. **Which LLM provider and model**, and whether the demo runs against it live or
   only against cached outputs.
