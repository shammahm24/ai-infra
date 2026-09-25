import { NextResponse } from "next/server";
import { isDatabaseConfigured, storeLead, type Lead } from "@/lib/leads-store";
import { isMailgunConfigured, sendEmail } from "@/lib/mailgun";
import { buildLeadConfirmation, buildLeadNotification } from "@/lib/lead-emails";
import { validateLead } from "@/lib/lead-validation";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

const RATE_LIMIT_WINDOW_MS = 10 * 60 * 1000;
const RATE_LIMIT_MAX = 5;

/**
 * Best-effort abuse control. It lives in process memory, so it only limits
 * repeated submissions that reach the same instance; a shared store is needed
 * if the form ever attracts meaningful traffic.
 */
const submissions = new Map<string, number[]>();

function isRateLimited(key: string): boolean {
  const now = Date.now();
  const recent = (submissions.get(key) ?? []).filter((at) => now - at < RATE_LIMIT_WINDOW_MS);
  recent.push(now);
  submissions.set(key, recent);

  if (submissions.size > 5000) {
    for (const [existingKey, times] of submissions) {
      if (times.every((at) => now - at >= RATE_LIMIT_WINDOW_MS)) submissions.delete(existingKey);
    }
  }

  return recent.length > RATE_LIMIT_MAX;
}

function clientKey(request: Request): string {
  const forwarded = request.headers.get("x-forwarded-for");
  return forwarded?.split(",")[0]?.trim() || request.headers.get("x-real-ip") || "unknown";
}

export async function POST(request: Request) {
  let payload: unknown;
  try {
    payload = await request.json();
  } catch {
    return NextResponse.json({ ok: false, error: "Invalid request body." }, { status: 400 });
  }

  if (typeof payload !== "object" || payload === null) {
    return NextResponse.json({ ok: false, error: "Invalid request body." }, { status: 400 });
  }

  const raw = payload as Record<string, unknown>;

  // Honeypot: hidden from people, frequently filled by bots. Answer as though
  // the submission succeeded so the bot learns nothing.
  if (typeof raw.website === "string" && raw.website.trim()) {
    return NextResponse.json({ ok: true });
  }

  const result = validateLead(raw);
  if (!result.ok) {
    return NextResponse.json({ ok: false, errors: result.errors }, { status: 400 });
  }

  if (isRateLimited(clientKey(request))) {
    return NextResponse.json(
      { ok: false, error: "Too many submissions from this network. Please try again later." },
      { status: 429 },
    );
  }

  const lead: Lead = {
    ...result.details,
    referrer: request.headers.get("referer"),
    userAgent: request.headers.get("user-agent"),
  };

  const meta = {
    to: process.env.LEAD_NOTIFICATION_EMAIL ?? "",
    submittedAt: new Date(),
    referrer: lead.referrer,
    userAgent: lead.userAgent,
  };

  const databaseConfigured = isDatabaseConfigured();
  const mailConfigured = isMailgunConfigured();

  let stored = false;
  if (databaseConfigured) {
    try {
      await storeLead(lead);
      stored = true;
    } catch (error) {
      console.error("[leads] database write failed", error);
    }
  }

  let notified = false;
  let confirmationSent = false;
  if (mailConfigured) {
    if (meta.to) {
      try {
        await sendEmail({ to: meta.to, ...buildLeadNotification(lead, meta) });
        notified = true;
      } catch (error) {
        console.error("[leads] notification email failed", error);
      }
    } else {
      console.warn("[leads] LEAD_NOTIFICATION_EMAIL is unset; skipping internal notification");
    }

    try {
      await sendEmail({ to: lead.email, ...buildLeadConfirmation(lead, meta) });
      confirmationSent = true;
    } catch (error) {
      // The lead is already captured, so a failed autoresponder is not fatal.
      console.error("[leads] confirmation email failed", error);
    }
  }

  if (!stored && !notified) {
    // Nothing captured this submission. Report it precisely: a *failed*
    // transport is a different problem from an absent one, and neither may be
    // reported to the visitor as success.
    const anyConfigured = databaseConfigured || mailConfigured;

    console.error("[leads] submission not captured", {
      database: databaseConfigured ? "configured but failed" : "not configured",
      mail: mailConfigured ? "configured but failed" : "not configured",
      notificationRecipient: meta.to ? "set" : "unset",
    });

    if (anyConfigured || process.env.NODE_ENV === "production") {
      return NextResponse.json(
        { ok: false, error: "We could not record your request. Please email us directly." },
        { status: 500 },
      );
    }

    // Local development with nothing configured at all: keep the form flow
    // testable on a machine that has no credentials.
    console.info("[leads] no storage or mail transport configured; logging submission", lead);
    return NextResponse.json({ ok: true, confirmationSent: false });
  }

  return NextResponse.json({ ok: true, confirmationSent });
}
