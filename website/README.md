# bredwood.com — ArchitectureOS marketing site

One-page marketing site for ArchitectureOS, with an attached blog, plus a lead
capture form that emails submissions to us and confirms receipt to the sender.

The site's job at this stage is **market validation**, not conversion: it should
generate conversations with engineering leaders, so the copy is deliberately
technical and free of marketing hype.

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

### Form fields

Name, Company, Role, Team Size, Biggest Architecture Challenge, Email.

The hero's "Become a Design Partner" CTA and the design partner section CTA link
to `/?interest=design-partner#contact`, which preselects the interest on the
form. That value is stored alongside the lead and reflected in the notification
subject line, so you can tell the two audiences apart.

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
`.next/standalone`, `.next/static` and `content/`. The container listens on port
3000 as a non-root user.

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

The hero diagram (`src/components/ArchitectureGraph.tsx`) shows declared intent
and observed reality reconciled into one architecture model, using burgundy for
declared inputs and sage for observed ones.

---

## Structure

```
src/app/            routes (landing page, blog, api/leads, sitemap, robots)
src/components/     landing page sections and shared chrome
src/lib/            site config, blog loader, validation, Mailgun, PostgreSQL
content/blog/       markdown posts
db/schema.sql       leads table
scripts/            dependency-free lead capture checks
```

Single sources of truth worth knowing about:

- `src/lib/site.ts` — brand name, tagline, URL and navigation. The brand is
  currently the domain name and is expected to change; renaming it is a one-line
  edit here.
- `src/lib/lead-validation.ts` — the only place form validation rules live.

---

## Known limitations

- The API rate limiter is per-process memory; a shared store is needed if the
  form ever attracts meaningful traffic.
- Confirmation emails are plain text.
- The brand name and tagline are provisional.
