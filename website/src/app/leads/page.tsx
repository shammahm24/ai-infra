import type { Metadata } from "next";
import type { ReactNode } from "react";
import { isDatabaseConfigured, listLeads, type LeadRecord } from "@/lib/leads-store";
import { interestLabels, isInterest } from "@/lib/site";
import { TEAM_SIZES } from "@/lib/lead-validation";

/** Always read live from the database; never prerender. */
export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "Signups",
  robots: { index: false, follow: false },
};

const submittedAt = new Intl.DateTimeFormat("en-US", {
  year: "numeric",
  month: "short",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  timeZone: "UTC",
});

function interestLabel(value: string | null): string {
  return isInterest(value) ? interestLabels[value] : "Unspecified";
}

function Stat({ label, value }: { label: string; value: number | string }) {
  return (
    <div className="border-l-2 border-burgundy/30 pl-3">
      <p className="text-[1.35rem] font-bold leading-none text-ink">{value}</p>
      <p className="mt-1.5 text-[0.6875rem] uppercase tracking-[0.12em] text-ink-mute">{label}</p>
    </div>
  );
}

function Notice({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="card border-sage/40 p-6">
      <h2 className="text-[0.9375rem] text-ink">{title}</h2>
      <div className="mt-3 space-y-3 text-[0.8125rem] text-ink-soft">{children}</div>
    </div>
  );
}

function LeadEntry({ lead }: { lead: LeadRecord }) {
  const meta = [lead.role, lead.company, lead.teamSize && `${lead.teamSize} engineers`].filter(
    Boolean,
  );

  return (
    <article className="border-t border-ink/8 py-5">
      <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-2">
        <div className="min-w-0">
          <h3 className="text-[0.9375rem] text-ink">{lead.name}</h3>
          {meta.length > 0 && (
            <p className="mt-1 text-[0.75rem] text-ink-mute">{meta.join(" · ")}</p>
          )}
        </div>

        <div className="text-right">
          <span className="chip border-burgundy/30 bg-burgundy/5 text-burgundy">
            {interestLabel(lead.interest)}
          </span>
          <p className="mt-1.5 text-[0.6875rem] text-ink-mute">
            <time dateTime={lead.createdAt}>{submittedAt.format(new Date(lead.createdAt))}</time>
          </p>
        </div>
      </div>

      {lead.challenge && (
        <p className="mt-3 whitespace-pre-line text-[0.875rem] text-ink-soft">{lead.challenge}</p>
      )}

      <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1 text-[0.75rem]">
        <a
          href={`mailto:${lead.email}`}
          className="text-burgundy transition-colors hover:text-burgundy-deep"
        >
          {lead.email}
        </a>
        {lead.referrer && <span className="text-ink-mute">via {lead.referrer}</span>}
      </div>
    </article>
  );
}

export default async function LeadsPage() {
  let body: ReactNode;

  if (!isDatabaseConfigured()) {
    body = (
      <Notice title="No database configured">
        <p>
          Set <code className="text-burgundy">DATABASE_URL</code> to the PostgreSQL connection
          string and restart the app. Until then submissions are emailed but never persisted, so
          there is nothing to list here.
        </p>
      </Notice>
    );
  } else {
    let leads: LeadRecord[] = [];
    let failure: string | null = null;

    try {
      leads = await listLeads();
    } catch (error) {
      failure = error instanceof Error ? error.message : String(error);
    }

    if (failure) {
      body = (
        <Notice title="Could not read the database">
          <p>
            The connection to PostgreSQL failed. Check that <code>DATABASE_URL</code> is correct and
            reachable from this container.
          </p>
          <pre className="overflow-x-auto rounded-md border border-ink/10 bg-white/70 p-3 text-[0.75rem] text-ink-soft">
            {failure}
          </pre>
        </Notice>
      );
    } else if (leads.length === 0) {
      body = (
        <Notice title="No signups yet">
          <p>
            The database is connected and the <code>leads</code> table exists. Submissions will
            appear here as they arrive.
          </p>
        </Notice>
      );
    } else {
      const byInterest = new Map<string, number>();
      const byTeamSize = new Map<string, number>();

      for (const lead of leads) {
        const interest = interestLabel(lead.interest);
        byInterest.set(interest, (byInterest.get(interest) ?? 0) + 1);

        const size = lead.teamSize ?? "Unspecified";
        byTeamSize.set(size, (byTeamSize.get(size) ?? 0) + 1);
      }

      const teamSizes = [
        ...TEAM_SIZES.filter((size) => byTeamSize.has(size)),
        ...[...byTeamSize.keys()].filter((size) => !(TEAM_SIZES as readonly string[]).includes(size)),
      ];

      const uniqueEmails = [...new Set(leads.map((lead) => lead.email))];

      body = (
        <>
          <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
            <Stat label="Total signups" value={leads.length} />
            {[...byInterest.entries()].map(([label, count]) => (
              <Stat key={label} label={label} value={count} />
            ))}
          </div>

          <div className="mt-8">
            <h2 className="text-[0.6875rem] font-semibold uppercase tracking-[0.16em] text-ink-mute">
              Team size
            </h2>
            <ul className="mt-3 flex flex-wrap gap-2">
              {teamSizes.map((size) => (
                <li key={size} className="chip">
                  {size} <span className="text-ink">{byTeamSize.get(size)}</span>
                </li>
              ))}
            </ul>
          </div>

          <details className="card mt-8 p-4">
            <summary className="cursor-pointer text-[0.8125rem] font-semibold text-ink [&::-webkit-details-marker]:hidden">
              Email list for outreach · {uniqueEmails.length} unique
            </summary>
            <p className="mt-3 select-all text-[0.75rem] break-all text-ink-soft">
              {uniqueEmails.join(", ")}
            </p>
          </details>

          <div className="mt-10">
            <h2 className="text-[0.6875rem] font-semibold uppercase tracking-[0.16em] text-ink-mute">
              Responses · newest first
            </h2>
            <div className="mt-4">
              {leads.map((lead) => (
                <LeadEntry key={lead.id} lead={lead} />
              ))}
            </div>
          </div>
        </>
      );
    }
  }

  return (
    <div className="relative z-10 py-12 sm:py-16">
      <div className="shell">
        <header className="max-w-3xl">
          <p className="eyebrow text-burgundy">Internal</p>
          <h1 className="mt-3 text-[1.55rem] text-ink sm:text-[2rem]">Signups</h1>
          <p className="mt-3 text-[0.8125rem] text-ink-soft">
            Every captured submission, newest first. Timestamps are shown in UTC. This page is
            excluded from search engines and protected by the credentials in{" "}
            <code className="text-burgundy">ADMIN_USERNAME</code> and{" "}
            <code className="text-burgundy">ADMIN_PASSWORD</code>.
          </p>
        </header>

        <div className="mt-10">{body}</div>
      </div>
    </div>
  );
}
