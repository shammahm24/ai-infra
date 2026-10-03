# bredwood.com — ArchitectureOS marketing site

One-page marketing site for ArchitectureOS, with an attached blog, plus a lead
capture form that emails submissions to us and confirms receipt to the sender.

The site's job at this stage is **market validation**, not conversion: it should
generate conversations with engineering leaders, so the copy is deliberately
technical and free of marketing hype.

## What the site says

**Agentic DevOps for multi-cloud infrastructure.** ArchitectureOS designs,
deploys and maintains cloud infrastructure: connect a repository, choose between
up to three costed designs, then generate, deploy and maintain the Terraform
across AWS and GCP.

Copy constraints agreed with the business, worth preserving through edits:

- **Multi-cloud only.** Do not claim hybrid or on-premises support.
- **"Portable by design"**, never failover or one-click migration between
  providers.
- **No pricing on the site yet** — the platform's credit-based model is not
  settled.
- Security claims stay at the level of **principles** (read-only first, scoped and
  revocable write access, secrets in the customer's cloud, production gated), not
  implementation promises.
- **Nothing is built yet**, so the site must not imply a live product. The hero and
  footer both say it is in development with design partners.

Two cost concepts, easy to conflate: the *customer's* infrastructure cost per
design is a headline feature; the *platform's* own pricing is not published.

- Next.js 15 (App Router) + TypeScript
- Tailwind CSS v4
- `marked` for blog markdown, `pg` for optional PostgreSQL capture
- Mailgun for outbound email, PostHog for analytics
- Deployed as a standalone container (Coolify / VPS)

---

## Getting started

```bash
cd website
npm install
cp .env.example .env.local   # fill in the values you need
npm run dev                  # http://localhost:3000
```

Other scripts:

| Script              | Purpose                                              |
| ------------------- | ---------------------------------------------------- |
| `npm run dev`       | Development server                                   |
| `npm run build`     | Production build (`output: "standalone"`)            |
| `npm start`         | Serve a production build                             |
| `npm run typecheck` | `tsc --noEmit`                                       |
| `npm test`          | Checks for validation, email bodies and Mailgun call |

The form works without any credentials in development: submissions are logged
to the server console instead of being stored or emailed.

---

## Environment variables

See `.env.example` for the full list with comments.

| Variable                   | Required | Notes                                                        |
| -------------------------- | -------- | ------------------------------------------------------------ |
| `NEXT_PUBLIC_SITE_URL`     | yes      | Canonical URL, used for metadata, sitemap and emails          |
| `NEXT_PUBLIC_CONTACT_EMAIL`| no       | Shown as the contact address in the footer and contact section |
| `NEXT_PUBLIC_POSTHOG_KEY`  | no       | Analytics is inert when empty                                 |
| `NEXT_PUBLIC_POSTHOG_HOST` | no       | Defaults to US cloud                                          |
| `MAILGUN_API_KEY`          | yes in prod | Mailgun private API key                                    |
| `MAILGUN_DOMAIN`           | yes in prod | Sending domain, e.g. `mg.matasva.com`                      |
| `MAILGUN_API_BASE`         | no       | `https://api.mailgun.net` (US) or `...eu.mailgun.net` (EU)     |
| `MAILGUN_FROM_EMAIL`       | yes in prod | Must be on the Mailgun domain, e.g. `bredwood <hello@mg.matasva.com>` |
| `MAILGUN_REPLY_TO`         | no       | Default `Reply-To` for outbound mail                          |
| `LEAD_NOTIFICATION_EMAIL`  | yes in prod | Your real mailbox for "new request" notifications           |
| `DATABASE_URL`             | no       | When set, every submission is persisted to PostgreSQL          |
| `DATABASE_SSL`             | no       | `require` or `disable`; otherwise `sslmode` from the URL wins  |
| `ADMIN_USERNAME`           | yes      | Temporary HTTP Basic auth for `/leads`; unset means 503        |
| `ADMIN_PASSWORD`           | yes      | Pick a long random value; sent on every request, so use HTTPS  |

> `NEXT_PUBLIC_*` values are inlined at **build** time, so they must be present
> in the build environment, not only at runtime.

---

## Lead capture

`POST /api/leads` (`src/app/api/leads/route.ts`) does the following:

1. Rejects a filled honeypot field (`website`) while returning a success
   response, so bots learn nothing.
2. Validates the submission (`src/lib/lead-validation.ts`).
3. Applies a best-effort in-memory rate limit (5 submissions per 10 minutes per
   client IP).
4. Stores the lead in PostgreSQL when `DATABASE_URL` is set.
5. Emails a notification to `LEAD_NOTIFICATION_EMAIL` with `Reply-To` set to the
   prospect, so replying from your inbox answers them directly.
6. Emails a confirmation to the sender, echoing back the challenge they
   described.

Failure semantics: a failed autoresponder is not fatal, because the lead is
already captured. If neither PostgreSQL nor Mailgun is configured, production
returns `500` and development logs the submission. A submission counts as
captured if it was stored **or** the notification was sent.

The `leads` table is created on first write; `db/schema.sql` holds the same
definition for environments that provision the database up front.

### Mailgun troubleshooting

Start with the discriminating question: **does the same key work from somewhere
else?** If another application or host succeeds with that key while this one
fails, the credential is fine and the problem is where the request comes from.
The usual culprit is **IP allowlisting**, where Mailgun restricts a key to
specific source IPs: the key is valid, but it is not valid *from here*. Check the
allowlist against the **failing server's outbound address** — not the machine you
happen to be testing from, which is a different IP entirely.

Otherwise, a `401 Forbidden` from Mailgun is almost always a credential problem,
not a code problem:

1. **Region.** US and EU are separate accounts with separate endpoints. If the
   domain was created in the EU, set `MAILGUN_API_BASE=https://api.eu.mailgun.net`.
   Pointing at the wrong region returns `401 Forbidden`, and it is the most
   common cause.
2. **Key type.** Sending needs the **private** key (`key-…`). A `pubkey-…`
   validation key always fails.
3. **Quotes and whitespace.** Values pasted into a hosting UI can keep literal
   quotes or a trailing space, and either invalidates the credential.
4. **A `NEXT_PUBLIC_` prefix.** Anything prefixed `NEXT_PUBLIC_` is inlined into
the browser bundle, so `NEXT_PUBLIC_MAILGUN_API_KEY` would leak the private key
to every visitor. These variables are server-only, and the config check flags the
prefix if it ever appears.
5. **A key that was disabled or deleted.** Mailgun revokes keys it detects in
public sources, and a key placed in a `NEXT_PUBLIC_` variable or committed to a
public repository counts as public. If a key vanishes from the dashboard, check
for a Mailgun security notice before assuming the replacement is broken.

After rotating a key, confirm the running process actually loaded it. The config
report prints `key id` (the last four characters, to compare against the
dashboard) and a non-reversible `key fingerprint` (to compare two environments),
and a failed send names the key it used. A process that was never restarted keeps
the old value, which looks exactly like the new key being rejected.

Give each application its own key. Sharing one key across two sites means a
revocation, a rotation, or a leak in either one takes both down.

Sending goes through the official `mailgun.js` SDK, wired to Node's built-in
fetch (`useFetch: true`) with the platform `FormData`. The `form-data` package
with the axios transport is the other supported pairing, but the SDK rejects
combining that package with the fetch client, so it is deliberately unused. The
SDK and its transitive dependencies stay out of the browser bundle; only
`.next/server/app/api/leads/route.js` contains them.

Run the diagnostic, which checks all of the above and verifies the key against
the configured endpoint without ever printing the key:

```bash
npm run check:mailgun                # inspect the config, verify the key
npm run check:mailgun -- you@x.com   # additionally send a real test message
```

If a rejection body is plain text such as `Forbidden` rather than JSON, then
something other than Mailgun answered the request — in practice an outbound
proxy. Rejections now name the endpoint, quote the response, and list detected
config problems, so the server log alone is usually enough to diagnose.

An unset `LEAD_NOTIFICATION_EMAIL` only skips the internal notification;
submissions are still stored in PostgreSQL and listed at `/leads`. A *failed*
transport is treated differently from an absent one: if storage is configured but
broken, the submission is not reported to the visitor as success.

### Form fields

Name, Company, Role, Team Size, Biggest Architecture Challenge, Email.

The hero's "Become a Design Partner" CTA and the design partner section CTA link
to `/?interest=design-partner#contact`, which preselects the interest on the
form. That value is stored alongside the lead and reflected in the notification
subject line, so you can tell the two audiences apart.

---

## Viewing signups

`/leads` lists every captured submission, newest first, with a summary strip
(total, split by interest, and a team-size breakdown) plus a collapsible
comma-separated email list for outreach.

Access is guarded by **HTTP Basic auth** using `ADMIN_USERNAME` and
`ADMIN_PASSWORD`. This is a deliberate, temporary measure for an internal
interest list: no sessions, no user table, no login page. The trade-offs:

- Credentials are sent base64-encoded on **every** request, so the route must
  only be reachable over HTTPS. Coolify terminates TLS in front of the container.
- Unset credentials fail **closed** with a `503` rather than exposing the list.
- "Logging out" means closing the browser or using a private window; there is no
  logout button.
- There is no rate limiting on failed auth attempts, so use a long random
  password.
- The single shared secret carries no notion of who viewed what.

The page is `noindex`ed, disallowed in `robots.txt`, served `Cache-Control:
no-store`, and is server-rendered on every request. Reads are capped at 500 rows
(newest first); there is no pagination yet because the target is tens of leads.

The credentials are read from the process environment at request time and are
never inlined into the build, so **rotating the password only needs an env
change and a restart, not a rebuild**. The middleware matcher in
`src/middleware.ts` is the only thing protecting the data: if a future route
exposes lead data, extend that matcher.

---

## Blog

Posts are markdown files in `content/blog/`. Add one and it appears in the index,
the landing page highlight (latest three), and the sitemap.

```markdown
---
title: Your Post Title
description: One or two sentences used on the index card and in page metadata.
date: 2026-01-14
author: bredwood
tags: [architecture-drift, platform-engineering]
---

Body in markdown. `##` for sections, `###` for subsections. Do not add an `#`
heading — the title comes from the frontmatter.
```

Reading time is computed from the body. The slug is the filename. Posts are
statically generated at build time, so a new post needs a rebuild. Markdown is
authored in-repo and rendered without sanitising — do not feed user input
through `src/lib/posts.ts`.

---

## Deployment (Coolify / VPS)

The `Dockerfile` builds a Next.js standalone image: dependencies, then
`npm run build`, then a minimal `node:22-alpine` runner that copies
`.next/standalone`, `.next/static`, `content/` and `public/`. The container
listens on port 3000 as a non-root user.

The `public/` copy is not optional: Next's standalone output does not include it,
so any static asset is served fine in local dev and 404s in the container
without that line.

In Coolify, set the environment variables above on the application, including
the `NEXT_PUBLIC_*` ones, and expose port 3000. Point the domain at the
container and terminate TLS in front of it.

---

## Design system

Tokens live in `src/app/globals.css` under `@theme`:

| Token                | Value     | Role                                  |
| -------------------- | --------- | ------------------------------------- |
| `--color-ink`        | `#0a0a0b` | Headings (bold) and body copy         |
| `--color-mist`       | `#f4f5f6` | Page background                       |
| `--color-burgundy`   | `#7a1c2e` | Primary accent, CTAs, declared intent |
| `--color-sage`       | `#4f7c5f` | Secondary accent, "synchronized" state |

Typography is JetBrains Mono throughout (self-hosted via `next/font`), which
gives the site its technical, code-like feel.

The background (`src/components/Backdrop.tsx`) layers a cloudy wash, a faded
blueprint grid, a grain overlay and slow-drifting bubbles. All of it is
decorative, sits behind the content, and stops animating under
`prefers-reduced-motion`.

The hero visual (`src/components/PipelineDiagram.tsx`) renders the product
pipeline — understand, design, validate, production, operate — as flow content
rather than a fixed-width graphic, so it reflows on narrow screens instead of
widening the page. Operate loops back into design, which is the point of the
product.

---

## Structure

```
src/app/            routes (landing page, blog, api/leads, leads, sitemap, robots)
src/components/     landing page sections and shared chrome
src/lib/            site config, blog loader, validation, auth, Mailgun, PostgreSQL
src/middleware.ts   Basic auth in front of /leads
content/blog/       markdown posts
db/schema.sql       leads table
public/screenshots/ interface previews used by the Product preview section
scripts/            dependency-free checks for lead capture and admin auth
```

Single sources of truth worth knowing about:

- `src/lib/site.ts` — brand name, tagline, URL and navigation. The brand is
  currently the domain name and is expected to change; renaming it is a one-line
  edit here.
- `src/lib/lead-validation.ts` — the only place form validation rules live.
- `src/middleware.ts` — the only thing standing between the internet and the
  signup list.

---

## Known limitations

- The signup viewer uses one shared Basic auth credential, with no rate limiting
  on failed attempts and no logout. Keep it on HTTPS and treat it as temporary.
- The API rate limiter is per-process memory; a shared store is needed if the
  form ever attracts meaningful traffic.
- Confirmation emails are plain text.
- `/leads` reads the newest 500 rows with no pagination, search, or CSV export.
- The brand name and tagline are provisional.
