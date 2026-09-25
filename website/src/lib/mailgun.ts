import { createHash } from "node:crypto";
import Mailgun from "mailgun.js";

const DEFAULT_API_BASE = "https://api.mailgun.net";

export type EmailMessage = {
  to: string;
  subject: string;
  text: string;
  html?: string;
  replyTo?: string;
};

export type MailgunConfigReport = {
  configured: boolean;
  apiBase: string;
  domain: string | null;
  from: string | null;
  /** Last four characters of the key, to match against the Mailgun dashboard. */
  keyId: string | null;
  /** Length only; useful for spotting a value that is the wrong credential type. */
  keyLength: number | null;
  /** Non-reversible identifier, to compare keys across environments. */
  keyFingerprint: string | null;
  /** Human-readable problems with the environment. Never contains the API key. */
  issues: string[];
};

/** The subset of the Mailgun messages payload this site actually sends. */
export type MessagePayload = {
  from: string;
  to: string;
  subject: string;
  text: string;
  html?: string;
  "h:Reply-To"?: string;
};

export function isMailgunConfigured(): boolean {
  return Boolean(
    process.env.MAILGUN_API_KEY &&
      process.env.MAILGUN_DOMAIN &&
      process.env.MAILGUN_FROM_EMAIL,
  );
}

/** US and EU Mailgun regions are separate accounts with separate endpoints. */
export function mailgunApiBase(): string {
  return (process.env.MAILGUN_API_BASE ?? DEFAULT_API_BASE).replace(/\/$/, "");
}

function addressDomain(value: string): string | null {
  const angle = /<([^>]+)>/.exec(value);
  const address = (angle ? angle[1] : value).trim();
  const at = address.lastIndexOf("@");
  return at === -1 ? null : address.slice(at + 1).trim().toLowerCase();
}

/**
 * Enough of the key to answer "is the process using the key I think it is?"
 * against the Mailgun dashboard, without disclosing anything usable.
 */
function keyIdentifier(apiKey: string | undefined): string | null {
  if (!apiKey || apiKey.length < 12) return null;
  return `…${apiKey.slice(-4)}`;
}

/** Stable, non-reversible: lets two environments prove they hold the same key. */
function keyFingerprint(apiKey: string | undefined): string | null {
  if (!apiKey) return null;
  return createHash("sha256").update(apiKey).digest("hex").slice(0, 8);
}

/**
 * Describes the Mailgun configuration and lists likely misconfigurations.
 *
 * The API key itself is never included in the output. The checks cover the
 * failures that otherwise surface only as an opaque "401 Forbidden": a public
 * key instead of a private one, values that picked up quotes or whitespace on
 * their way into the environment, a From address on a domain Mailgun does not
 * manage, and the `NEXT_PUBLIC_` prefix that would leak the key into the
 * browser bundle.
 */
export function describeMailgunConfig(): MailgunConfigReport {
  const apiKey = process.env.MAILGUN_API_KEY;
  const domain = process.env.MAILGUN_DOMAIN;
  const from = process.env.MAILGUN_FROM_EMAIL;
  const issues: string[] = [];

  for (const [name, value] of [
    ["MAILGUN_API_KEY", apiKey],
    ["MAILGUN_DOMAIN", domain],
    ["MAILGUN_FROM_EMAIL", from],
  ] as const) {
    if (!value) {
      issues.push(`${name} is not set.`);
      continue;
    }
    if (value !== value.trim()) {
      issues.push(
        `${name} has leading or trailing whitespace, which invalidates the credential.`,
      );
    } else if (/^["']|["']$/.test(value)) {
      issues.push(
        `${name} appears to include surrounding quotes; store the bare value without them.`,
      );
    }
    if (/[\r\n]/.test(value)) {
      issues.push(`${name} contains a line break.`);
    }
  }

  if (apiKey) {
    if (apiKey.startsWith("pubkey-")) {
      issues.push(
        "MAILGUN_API_KEY looks like a public validation key; sending requires the private key (key-…).",
      );
    } else if (!apiKey.startsWith("key-")) {
      // Heuristic only. It is derived from the legacy key format, so it must not
      // read as authoritative; a value straight from the dashboard wins.
      issues.push(
        `MAILGUN_API_KEY is ${apiKey.length} characters and does not begin with 'key-'. Legacy private keys are 'key-' followed by 32 hex characters, so this is probably a different credential type (sending keys, SMTP credentials and webhook signing keys are separate credentials, all rejected here). If the Mailgun dashboard shows this exact value under API keys, treat this check as stale and ignore it.`,
      );
    }
  }

  if (domain && from) {
    const fromDomain = addressDomain(from);
    if (fromDomain && fromDomain !== domain.trim().toLowerCase()) {
      issues.push(
        `MAILGUN_FROM_EMAIL is on ${fromDomain} but MAILGUN_DOMAIN is ${domain.trim()}; Mailgun rejects sending from a domain it does not manage.`,
      );
    }
  }

  // A NEXT_PUBLIC_ prefix would inline the key into the client bundle, exposing
  // it to every visitor. Flag it loudly if it ever appears in the environment.
  if (process.env.NEXT_PUBLIC_MAILGUN_API_KEY) {
    issues.push(
      "NEXT_PUBLIC_MAILGUN_API_KEY is set. Anything prefixed NEXT_PUBLIC_ is shipped to the browser, so this leaks the private API key to every visitor. Remove it and use MAILGUN_API_KEY.",
    );
  }

  return {
    configured: isMailgunConfigured(),
    apiBase: mailgunApiBase(),
    domain: domain ?? null,
    from: from ?? null,
    keyId: keyIdentifier(apiKey),
    keyLength: apiKey ? apiKey.length : null,
    keyFingerprint: keyFingerprint(apiKey),
    issues,
  };
}

function hintForStatus(status: number): string {
  if (status === 401 || status === 403) {
    return [
      status === 401
        ? "A 401 usually means the private API key is wrong, or MAILGUN_API_BASE points at the wrong region (https://api.mailgun.net for US, https://api.eu.mailgun.net for EU)."
        : "A 403 usually means the sending domain or from address is not accepted by this account.",
      "It can also mean the key is restricted to specific source IPs: IP allowlisting rejects a request based on which host made it, so the same key can work from one application and fail from another. When it works elsewhere, check the allowlist for this host's egress IP before suspecting the key. Note that the IP that matters is the failing server's outbound address, not the machine you are testing from.",
    ].join(" ");
  }
  if (status === 429) {
    return "Mailgun is rate limiting this account; check the plan's sending limits.";
  }
  return "";
}

/** Maps one of our messages onto the Mailgun messages endpoint payload. */
export function buildMessagePayload(
  message: EmailMessage,
  options: { from: string; replyTo?: string | null },
): MessagePayload {
  const payload: MessagePayload = {
    from: options.from,
    to: message.to,
    subject: message.subject,
    text: message.text,
  };

  if (message.html) payload.html = message.html;

  const replyTo = message.replyTo ?? options.replyTo;
  if (replyTo) payload["h:Reply-To"] = replyTo;

  return payload;
}

function extractFailure(error: unknown): { status?: number; detail: string } {
  if (typeof error === "object" && error !== null) {
    const candidate = error as { status?: unknown; details?: unknown; message?: unknown };
    const status = typeof candidate.status === "number" ? candidate.status : undefined;
    const detail =
      typeof candidate.details === "string" && candidate.details
        ? candidate.details
        : typeof candidate.message === "string"
          ? candidate.message
          : "";

    if (status !== undefined || detail) {
      return { status, detail: detail || "no detail provided" };
    }
  }

  return { detail: typeof error === "string" ? error : "unrecognised error" };
}

/**
 * Turns whatever the SDK threw into an actionable message: the endpoint, the
 * response, what the status means, and any detected config problems. The API
 * key is never included.
 */
export function formatSendFailure(error: unknown, context: { domain: string }): string {
  const { status, detail } = extractFailure(error);
  const report = describeMailgunConfig();

  return [
    status ? `Mailgun rejected the message (${status})` : "Mailgun request failed",
    `endpoint ${report.apiBase}/v3/${context.domain}/messages`,
    report.keyId ? `key in use ${report.keyId}` : "",
    `response: ${detail}`,
    status ? hintForStatus(status) : "",
    ...report.issues,
  ]
    .filter(Boolean)
    .join(" · ");
}

type MailgunClient = ReturnType<Mailgun["client"]>;

let cached: { key: string; url: string; client: MailgunClient } | null = null;

/**
 * The SDK is wired to Node's built-in fetch (`useFetch`) with the platform
 * FormData. The alternative — the `form-data` package with the axios transport —
 * is rejected by the SDK when combined with the fetch client, and would add a
 * dependency without changing what we send.
 *
 * Cached per (key, url) so rotating credentials takes effect without a restart
 * of the process in tests, while production builds the client once.
 */
function getClient(apiKey: string, url: string): MailgunClient {
  if (!cached || cached.key !== apiKey || cached.url !== url) {
    cached = {
      key: apiKey,
      url,
      client: new Mailgun(FormData).client({
        username: "api",
        key: apiKey,
        url,
        useFetch: true,
      }),
    };
  }
  return cached.client;
}

/**
 * Sends a message through the Mailgun messages API.
 * Throws when Mailgun is not configured or the API rejects the message.
 */
export async function sendEmail(message: EmailMessage): Promise<void> {
  const apiKey = process.env.MAILGUN_API_KEY;
  const domain = process.env.MAILGUN_DOMAIN;
  const from = process.env.MAILGUN_FROM_EMAIL;

  if (!apiKey || !domain || !from) {
    throw new Error("Mailgun is not configured (MAILGUN_API_KEY, MAILGUN_DOMAIN, MAILGUN_FROM_EMAIL)");
  }

  const payload = buildMessagePayload(message, {
    from,
    replyTo: process.env.MAILGUN_REPLY_TO ?? null,
  });

  try {
    await getClient(apiKey, mailgunApiBase()).messages.create(domain, payload);
  } catch (error) {
    throw new Error(formatSendFailure(error, { domain }));
  }
}
