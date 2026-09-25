/**
 * Dependency-free checks for the lead capture path: form validation, the
 * Mailgun request we build, and the email bodies we send.
 *
 * Run with `npm test` (compiles this file and the libs it imports to
 * .test-build, then executes the emitted JavaScript with node).
 */
import {
  buildMessagePayload,
  describeMailgunConfig,
  formatSendFailure,
  isMailgunConfigured,
  sendEmail,
} from "../src/lib/mailgun";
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
section("buildMessagePayload");

{
  const payload = buildMessagePayload({ to: "a@b.co", subject: "S", text: "T" }, { from: "F <f@x.co>", replyTo: "r@x.co" });
  check(
    "maps the core fields",
    payload.from === "F <f@x.co>" && payload.to === "a@b.co" && payload.subject === "S" && payload.text === "T",
  );
  check("omits html when absent", !("html" in payload));
  check("applies the fallback reply-to", payload["h:Reply-To"] === "r@x.co");

  const rich = buildMessagePayload(
    { to: "a@b.co", subject: "S", text: "T", html: "<p>h</p>", replyTo: "own@x.co" },
    { from: "F <f@x.co>", replyTo: "fallback@x.co" },
  );
  check("includes html when present", rich.html === "<p>h</p>");
  check("prefers a per-message reply-to", rich["h:Reply-To"] === "own@x.co");

  const bare = buildMessagePayload({ to: "a@b.co", subject: "S", text: "T" }, { from: "F <f@x.co>", replyTo: null });
  check("omits reply-to when unset", !("h:Reply-To" in bare));
}

/* -------------------------------------------------------------------------- */
section("Sending through Mailgun");

process.env.MAILGUN_API_KEY = "key-test-123";
process.env.MAILGUN_DOMAIN = "mg.matasva.com";
process.env.MAILGUN_FROM_EMAIL = "bredwood <hello@mg.matasva.com>";
process.env.MAILGUN_API_BASE = "https://api.mailgun.net";
process.env.MAILGUN_REPLY_TO = "hello@bredwood.com";

type Captured = { url: string; method: string; authorization: string | null; body: string };

const realFetch = globalThis.fetch;

/**
 * Asserts a multipart field is present with exactly this value, without
 * depending on the boundary format.
 */
function hasField(body: string, name: string, value: string): boolean {
  const marker = `name="${name}"`;
  let index = body.indexOf(marker);

  while (index !== -1) {
    const rest = body.slice(index + marker.length);
    const separator = rest.indexOf("\r\n\r\n");
    if (separator !== -1 && rest.slice(separator + 4).startsWith(value)) return true;
    index = body.indexOf(marker, index + 1);
  }

  return false;
}

/**
 * Captures the outbound request. The SDK routes through global fetch and hands
 * it a Request object rather than a (url, init) pair, so both are handled.
 */
function stubFetch(status: number): { current: Captured | null } {
  const holder: { current: Captured | null } = { current: null };

  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const request = input instanceof Request ? input : new Request(String(input), init);

    holder.current = {
      url: request.url,
      method: request.method,
      authorization: request.headers.get("authorization"),
      body: await request.clone().text(),
    };

    return new Response(
      status === 200
        ? JSON.stringify({ id: "test", message: "Queued. Thank you." })
        : JSON.stringify({ message: "Forbidden" }),
      { status, headers: { "content-type": "application/json" } },
    );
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
  check("uses POST", captured.current?.method === "POST");
  check(
    "authenticates with basic api credentials",
    captured.current?.authorization === `Basic ${Buffer.from("api:key-test-123").toString("base64")}`,
    captured.current?.authorization ?? "(none)",
  );

  const body = captured.current?.body ?? "";
  check("sends a multipart body", body.includes("Content-Disposition: form-data"));
  check("sends the recipient", hasField(body, "to", "dana@acme.example"));
  check("sends the configured from address", hasField(body, "from", "bredwood <hello@mg.matasva.com>"));
  check("sends the subject", hasField(body, "subject", "Subject"));
  check("sends the text body", hasField(body, "text", "Body"));
  check("sets reply-to from env", hasField(body, "h:Reply-To", "hello@bredwood.com"));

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

  /* ------------------------------------------------------------------------ */
  section("describeMailgunConfig");

  const saved = {
    key: process.env.MAILGUN_API_KEY,
    from: process.env.MAILGUN_FROM_EMAIL,
  };

  const baseline = describeMailgunConfig();
  check("reports nothing for a valid config", baseline.issues.length === 0, baseline.issues.join(" "));
  check("reports the endpoint in use", baseline.apiBase === "https://api.mailgun.net");

  process.env.MAILGUN_API_KEY = "pubkey-abc123";
  check(
    "flags a public validation key",
    describeMailgunConfig().issues.some((issue) => issue.includes("public validation key")),
  );

  process.env.MAILGUN_API_KEY = "key-abc123 ";
  check(
    "flags trailing whitespace",
    describeMailgunConfig().issues.some((issue) => issue.includes("whitespace")),
  );

  process.env.MAILGUN_API_KEY = '"key-abc123"';
  check(
    "flags surrounding quotes",
    describeMailgunConfig().issues.some((issue) => issue.includes("quotes")),
  );

  process.env.MAILGUN_API_KEY = "key-abc123";
  process.env.MAILGUN_FROM_EMAIL = "bredwood <hello@bredwood.com>";
  check(
    "flags a from-domain mismatch",
    describeMailgunConfig().issues.some((issue) => issue.includes("does not manage")),
  );

  process.env.MAILGUN_FROM_EMAIL = saved.from;
  delete process.env.MAILGUN_API_KEY;
  check(
    "flags a missing key",
    describeMailgunConfig().issues.some((issue) => issue.includes("not set")),
  );
  check("reports configured false", describeMailgunConfig().configured === false);

  process.env.MAILGUN_API_KEY = saved.key;
  check(
    "never includes the key in its report",
    !JSON.stringify(describeMailgunConfig()).includes(saved.key as string),
  );
  check(
    "never includes the body of the key",
    !JSON.stringify(describeMailgunConfig()).includes((saved.key as string).slice(0, -4)),
  );

  const withKey = describeMailgunConfig();
  check(
    "reports a key id from the last four characters",
    withKey.keyId === `…${(saved.key as string).slice(-4)}`,
    withKey.keyId ?? "(none)",
  );
  check("reports a stable fingerprint", /^[0-9a-f]{8}$/.test(withKey.keyFingerprint ?? ""));
  check("reports the key length", withKey.keyLength === (saved.key as string).length);

  // Reproduces the reported symptom: a credential that is not the private API key.
  const wrongType = "sending-key-0123456789abcdef";
  process.env.MAILGUN_API_KEY = wrongType;
  const wrongTypeReport = describeMailgunConfig();
  check(
    "flags a credential that is not a private API key",
    wrongTypeReport.issues.some((issue) => issue.includes("does not begin with 'key-'")),
    wrongTypeReport.issues.join(" "),
  );
  check(
    "names the other credential types that also fail",
    wrongTypeReport.issues.some((issue) => issue.includes("SMTP credentials")),
  );
  check(
    "frames the format check as a heuristic that can be stale",
    wrongTypeReport.issues.some((issue) => issue.includes("ignore it")),
  );
  check("reports the length of the rejected key", wrongTypeReport.keyLength === wrongType.length);
  process.env.MAILGUN_API_KEY = saved.key;

  process.env.MAILGUN_API_KEY = "key-a-completely-different-key";
  const rotated = describeMailgunConfig();
  check("the fingerprint changes when the key changes", rotated.keyFingerprint !== withKey.keyFingerprint);
  check("the key id changes when the key changes", rotated.keyId !== withKey.keyId);
  process.env.MAILGUN_API_KEY = saved.key;

  process.env.NEXT_PUBLIC_MAILGUN_API_KEY = "key-leaked-into-the-browser";
  check(
    "flags a NEXT_PUBLIC_ key as a leak",
    describeMailgunConfig().issues.some((issue) => issue.includes("NEXT_PUBLIC_MAILGUN_API_KEY")),
  );
  delete process.env.NEXT_PUBLIC_MAILGUN_API_KEY;

  /* ------------------------------------------------------------------------ */
  section("formatSendFailure");

  const unauthorised = formatSendFailure({ status: 401, details: "Forbidden" }, { domain: "mg.matasva.com" });
  check(
    "names the endpoint that rejected the message",
    unauthorised.includes("https://api.mailgun.net/v3/mg.matasva.com/messages"),
  );
  check("includes the response detail", unauthorised.includes("response: Forbidden"));
  check(
    "names the key that was used",
    unauthorised.includes(`key in use …${(saved.key as string).slice(-4)}`),
    unauthorised,
  );
  check("explains what a 401 means", unauthorised.includes("wrong region"));
  check("points at IP allowlisting", unauthorised.includes("IP allowlisting"));
  check(
    "notes that the failing host's egress IP is what matters",
    unauthorised.includes("egress IP"),
  );
  check(
    "does not claim a plain-text body means a proxy",
    !unauthorised.includes("outbound proxy"),
  );

  const forbidden = formatSendFailure({ status: 403, details: "nope" }, { domain: "mg.matasva.com" });
  check("explains a 403", forbidden.includes("not accepted by this account"));
  check("also mentions allowlisting for a 403", forbidden.includes("IP allowlisting"));

  const transport = formatSendFailure(new Error("socket hang up"), { domain: "mg.matasva.com" });
  check("falls back to the error message", transport.includes("socket hang up"));
  check("does not print an undefined status", !transport.includes("undefined"));

  /* ------------------------------------------------------------------------ */
  section("A rejected send, end to end");

  const rejected = stubFetch(401);
  let thrown: string | null = null;
  try {
    await sendEmail({ to: "dana@acme.example", subject: "Subject", text: "Body" });
  } catch (error) {
    thrown = error instanceof Error ? error.message : String(error);
  }
  globalThis.fetch = realFetch;

  check("reached Mailgun before failing", rejected.current !== null);
  check("throws when Mailgun rejects the message", thrown !== null);
  check(
    "surfaces the status from the SDK error",
    Boolean(thrown?.includes("401")),
    thrown ?? "(nothing thrown)",
  );
  check("keeps the wrapped diagnostics", Boolean(thrown?.includes("IP allowlisting")));

  console.log(
    failures === 0
      ? "\nAll lead capture checks passed."
      : `\n${failures} lead capture check(s) failed.`,
  );
  process.exit(failures === 0 ? 0 : 1);
}

void run();
