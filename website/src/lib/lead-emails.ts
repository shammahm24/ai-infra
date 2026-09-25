import type { EmailMessage } from "./mailgun";
import { interestLabels, site } from "./site";
import type { Lead } from "./leads-store";

export type SubmissionMeta = {
  to: string;
  submittedAt: Date;
  referrer: string | null;
  userAgent: string | null;
};

/** Message body without a recipient, so callers control who it is delivered to. */
export type EmailBody = Omit<EmailMessage, "to">;

function firstName(name: string): string {
  return name.trim().split(/\s+/)[0] || "there";
}

function quote(text: string): string {
  return text
    .split(/\r?\n/)
    .map((line) => `> ${line}`)
    .join("\n");
}

/** Internal notification delivered to the team mailbox. */
export function buildLeadNotification(lead: Lead, meta: SubmissionMeta): EmailBody {
  const lines = [
    `New ${interestLabels[lead.interest].toLowerCase()} request from ${site.url}`,
    "",
    `Interest:   ${interestLabels[lead.interest]}`,
    `Name:       ${lead.name}`,
    `Company:    ${lead.company}`,
    `Role:       ${lead.role}`,
    `Team size:  ${lead.teamSize}`,
    `Email:      ${lead.email}`,
    "",
    "Biggest architecture challenge:",
    "",
    quote(lead.challenge),
    "",
    `Submitted:  ${meta.submittedAt.toISOString()}`,
  ];

  if (meta.referrer) lines.push(`Referrer:   ${meta.referrer}`);
  if (meta.userAgent) lines.push(`User agent: ${meta.userAgent}`);

  return {
    subject: `[${site.product}] ${interestLabels[lead.interest]} — ${lead.company} (${lead.teamSize})`,
    text: lines.join("\n"),
    // Replying to the notification answers the prospect directly.
    replyTo: lead.email,
  };
}

/** Confirmation delivered to the person who submitted the form. */
export function buildLeadConfirmation(lead: Lead, meta: SubmissionMeta): EmailBody {
  const closing = [
    "This is the only automated email you will get from us.",
    "",
    "If you would rather talk sooner, just reply to this message.",
    "",
    `— ${site.brand}`,
    site.url,
  ];

  if (lead.interest === "design-partner") {
    return {
      subject: `We received your ${site.product} design partner application`,
      text: [
        `Hi ${firstName(lead.name)},`,
        "",
        `Thanks for applying to the ${site.product} design partner program. This email confirms your application reached us.`,
        "",
        "Design partners work with us directly on roadmap priorities, get early product access, and receive preferred pricing. We are keeping the group small, so expect a personal reply within a few days.",
        "",
        "The challenge you described:",
        "",
        quote(lead.challenge),
        "",
        ...closing,
      ].join("\n"),
    };
  }

  return {
    subject: `You're on the ${site.product} early access list`,
    text: [
      `Hi ${firstName(lead.name)},`,
      "",
      `Thanks for your interest in ${site.product}. You are on the early access list, and this email confirms your details are with us.`,
      "",
      `${site.product} keeps architecture, infrastructure definitions, deployment configuration, and production reality synchronized, so engineering teams stop relying on diagrams that quietly go stale.`,
      "",
      "We will write to you when access opens.",
      "",
      "The challenge you described:",
      "",
      quote(lead.challenge),
      "",
      ...closing,
    ].join("\n"),
  };
}
