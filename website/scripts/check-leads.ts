/**
 * Dependency-free checks for the lead capture path: form validation, the
 * Mailgun request we build, and the email bodies we send.
 *
 * Run with `npm test` (compiles this file and the libs it imports to
 * .test-build, then executes the emitted JavaScript with node).
 */
import { isMailgunConfigured, sendEmail } from "../src/lib/mailgun";
import { validateLead, isValidEmail } from "../src/lib/lead-validation";
import { buildLeadConfirmation, buildLeadNotification } from "../src/lib/lead-emails";
import { site } from "../src/lib/site";
import type { Lead } from "../src/lib/leads-store";

let failures = 0;

function check(label: string, condition: boolean, detail?: string): void {
  if (condition) {
    console.log(`  ok    ${label}`);
    return;
  }
  failures += 1;
  console.error(`  FAIL  ${label}${detail ? ` — ${detail}` : ""}`);
}

function section(name: string): void {
  console.log(`\n${name}`);
}

const VALID_INPUT = {
  name: "Dana Reed",
  company: "Acme Corp",
  role: "VP Engineering",
  teamSize: "101-500",
  challenge: "Drift between Terraform and production.",
  email: "dana@acme.example",
};

const LEAD: Lead = {
  ...VALID_INPUT,
  interest: "early-access",
  referrer: "https://news.ycombinator.com/",
  userAgent: "Mozilla/5.0",
};

const META = {
  to: "founder@bredwood.com",
  submittedAt: new Date("2026-09-23T10:00:00Z"),
  referrer: "https://news.ycombinator.com/",
  userAgent: "Mozilla/5.0",
};

/* -------------------------------------------------------------------------- */
section("validateLead");

{
  const result = validateLead(VALID_INPUT);
  check("accepts a complete submission", result.ok);
  if (result.ok) {
    check("defaults interest to early-access", result.details.interest === "early-access");
    check("preserves the email", result.details.email === "dana@acme.example");
  }
}

{
  const result = validateLead({ ...VALID_INPUT, interest: "design-partner" });
  check(
    "passes through a known interest",
    result.ok && result.details.interest === "design-partner",
  );
}

{
  const result = validateLead({ ...VALID_INPUT, interest: "something-else" });
  check("falls back on an unknown interest", result.ok && result.details.interest === "early-access");
}

{
  const result = validateLead({ ...VALID_INPUT, name: "  Dana Reed  " });
  check("trims whitespace", result.ok && result.details.name === "Dana Reed");
}

{
  const result = validateLead({});
  check("rejects an empty submission", !result.ok && Object.keys(result.errors).length === 6);
  if (!result.ok) {
    check("reports every missing field", result.errors.challenge === "This field is required.");
  }
}

{
  const result = validateLead({ ...VALID_INPUT, email: "not-an-email" });
  check("rejects a malformed email", !result.ok && Boolean(result.errors.email));
}

{
  const result = validateLead({ ...VALID_INPUT, teamSize: "9-9" });
  check("rejects an unknown team size", !result.ok && Boolean(result.errors.teamSize));
}

{
  const result = validateLead({ ...VALID_INPUT, challenge: "x".repeat(2001) });
  check("rejects an over-long challenge", !result.ok && Boolean(result.errors.challenge));
}

{
  const result = validateLead({ ...VALID_INPUT, challenge: "x".repeat(2000) });
  check("accepts a challenge at the limit", result.ok);
}

{
  const result = validateLead({ ...VALID_INPUT, website: "http://spam.example" });
  check("ignores unknown keys such as the honeypot", result.ok);
}

section("isValidEmail");
check("accepts dana@acme.example", isValidEmail("dana@acme.example"));
check("accepts dana+tag@acme.co.uk", isValidEmail("dana+tag@acme.co.uk"));
check("rejects a missing @", !isValidEmail("dana.acme.example"));
check("rejects a missing tld", !isValidEmail("dana@acme"));
check("rejects embedded spaces", !isValidEmail("dana @acme.com"));

/* -------------------------------------------------------------------------- */
section("email bodies");

{
  const body = buildLeadNotification(LEAD, META);
  check("subject names the company", body.subject.includes("Acme Corp"));
  check("subject names the team size", body.subject.includes("101-500"));
  check("subject labels the interest", body.subject.includes("Early access"));
  check("reply-to is the prospect", body.replyTo === LEAD.email);
  check(
    "body carries the submitted fields",
    body.text.includes("Dana Reed") && body.text.includes("VP Engineering"),
  );
  check("body quotes the challenge", body.text.includes("> Drift between Terraform and production."));
  check("body records the submit time", body.text.includes("2026-09-23T10:00:00.000Z"));
  check("body records the referrer", body.text.includes("https://news.ycombinator.com/"));
}

{
  const body = buildLeadConfirmation(LEAD, META);
  check("greets the sender by first name", body.text.startsWith("Hi Dana,"));
  check("references early access", body.subject.includes("early access list"));
  check(
    "echoes the challenge",
    body.text.includes("> Drift between Terraform and production."),
  );
  check("signs off with the site url", body.text.includes(site.url));
}

{
  const body = buildLeadConfirmation({ ...LEAD, interest: "design-partner" }, META);
  check("uses the design partner subject", body.subject.toLowerCase().includes("design partner"));
  check("mentions roadmap access", body.text.includes("roadmap priorities"));
}

{
  const multiline = buildLeadConfirmation(
    { ...LEAD, challenge: "First line.\nSecond line." },
    META,
  );
  check(
    "quotes every line of a multi-line challenge",
    multiline.text.includes("> First line.\n> Second line."),
  );
}

/* -------------------------------------------------------------------------- */
section("Sending through Mailgun");

process.env.MAILGUN_API_KEY = "key-test-123";
process.env.MAILGUN_DOMAIN = "mg.matasva.com";
process.env.MAILGUN_FROM_EMAIL = "bredwood <hello@mg.matasva.com>";
process.env.MAILGUN_API_BASE = "https://api.mailgun.net";
process.env.MAILGUN_REPLY_TO = "hello@bredwood.com";

type Captured = { url: string; init: RequestInit };

const realFetch = globalThis.fetch;

function stubFetch(status: number): { current: Captured | null } {
  const holder: { current: Captured | null } = { current: null };
  globalThis.fetch = (async (url: string | URL, init?: RequestInit) => {
    holder.current = { url: String(url), init: init ?? {} };
    return new Response(status === 200 ? "{}" : '{"message":"rejected"}', { status });
  }) as typeof fetch;
  return holder;
}

async function run(): Promise<void> {
  check("isMailgunConfigured is true once env vars are set", isMailgunConfigured());

  const captured = stubFetch(200);
  await sendEmail({ to: "dana@acme.example", subject: "Subject", text: "Body" });

  check(
    "posts to the configured domain endpoint",
    captured.current?.url === "https://api.mailgun.net/v3/mg.matasva.com/messages",
    captured.current?.url,
  );
  check("uses POST", captured.current?.init.method === "POST");

  const headers = (captured.current?.init.headers ?? {}) as Record<string, string>;
  check(
    "authenticates with basic api credentials",
    headers.Authorization === `Basic ${Buffer.from("api:key-test-123").toString("base64")}`,
  );

  const form = captured.current?.init.body as FormData;
  check("sends the recipient", form?.get("to") === "dana@acme.example");
  check("sends the configured from address", form?.get("from") === "bredwood <hello@mg.matasva.com>");
  check("sends the subject", form?.get("subject") === "Subject");
  check("sends the text body", form?.get("text") === "Body");
  check("sets reply-to from env", form?.get("h:Reply-To") === "hello@bredwood.com");

  const failing = stubFetch(401);
  let threw = false;
  try {
    await sendEmail({ to: "dana@acme.example", subject: "Subject", text: "Body" });
  } catch (error) {
    threw = true;
    check("reports the mailgun status in the error", String(error).includes("401"));
  }
  check("throws when mailgun rejects the message", threw);
  check("reached the endpoint before failing", failing.current !== null);

  globalThis.fetch = realFetch;

  console.log(
    failures === 0
      ? "\nAll lead capture checks passed."
      : `\n${failures} lead capture check(s) failed.`,
  );
  process.exit(failures === 0 ? 0 : 1);
}

void run();
