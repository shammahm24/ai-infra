import { Pool } from "pg";
import type { Interest } from "./site";

export type Lead = {
  name: string;
  email: string;
  company: string;
  role: string;
  teamSize: string;
  challenge: string;
  interest: Interest;
  referrer: string | null;
  userAgent: string | null;
};

const SCHEMA = `
  create table if not exists leads (
    id bigserial primary key,
    created_at timestamptz not null default now(),
    name text not null,
    email text not null,
    company text,
    role text,
    team_size text,
    challenge text,
    interest text,
    referrer text,
    user_agent text
  );
  create index if not exists leads_created_at_idx on leads (created_at desc);
  create index if not exists leads_email_idx on leads (email);
`;

const MAX_LISTED_LEADS = 500;

let pool: Pool | null = null;
let schemaReady: Promise<void> | null = null;

export function isDatabaseConfigured(): boolean {
  return Boolean(process.env.DATABASE_URL);
}

function getPool(): Pool {
  if (!pool) {
    const sslSetting = process.env.DATABASE_SSL;
    const created = new Pool({
      connectionString: process.env.DATABASE_URL,
      max: 5,
      // Undefined lets pg honour sslmode from the connection string.
      ssl:
        sslSetting === "require"
          ? { rejectUnauthorized: false }
          : sslSetting === "disable"
            ? false
            : undefined,
    });

    // Servers and poolers (Neon included) drop idle connections. Without this
    // listener the event is unhandled and can terminate the process.
    created.on("error", (error) => {
      console.error("[leads] idle postgres client error:", error.message);
    });

    pool = created;
  }
  return pool;
}

/**
 * The table is created on first write so a fresh environment works without a
 * separate migration step. `db/schema.sql` holds the same definition for
 * environments that provision the database up front.
 */
function ensureSchema(): Promise<void> {
  if (!schemaReady) {
    schemaReady = getPool()
      .query(SCHEMA)
      .then(() => undefined)
      .catch((error: unknown) => {
        schemaReady = null;
        throw error;
      });
  }
  return schemaReady;
}

export async function storeLead(lead: Lead): Promise<void> {
  await ensureSchema();
  await getPool().query(
    `insert into leads (name, email, company, role, team_size, challenge, interest, referrer, user_agent)
     values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
    [
      lead.name,
      lead.email,
      lead.company,
      lead.role,
      lead.teamSize,
      lead.challenge,
      lead.interest,
      lead.referrer,
      lead.userAgent,
    ],
  );
}

export type LeadRecord = {
  id: string;
  createdAt: string;
  name: string;
  email: string;
  company: string | null;
  role: string | null;
  teamSize: string | null;
  challenge: string | null;
  interest: string | null;
  referrer: string | null;
};

type LeadRow = {
  id: string;
  created_at: Date;
  name: string;
  email: string;
  company: string | null;
  role: string | null;
  team_size: string | null;
  challenge: string | null;
  interest: string | null;
  referrer: string | null;
};

/**
 * Newest first, capped at MAX_LISTED_LEADS. The cap keeps the viewer fast and
 * bounded; there is no pagination yet because the target is tens of leads.
 *
 * Reads run through ensureSchema so a freshly provisioned database shows an
 * empty list rather than an error.
 */
export async function listLeads(): Promise<LeadRecord[]> {
  await ensureSchema();

  const { rows } = await getPool().query<LeadRow>(
    `select id::text as id, created_at, name, email, company, role, team_size, challenge, interest, referrer
     from leads
     order by created_at desc
     limit $1`,
    [MAX_LISTED_LEADS],
  );

  return rows.map((row) => ({
    id: row.id,
    createdAt: row.created_at.toISOString(),
    name: row.name,
    email: row.email,
    company: row.company,
    role: row.role,
    teamSize: row.team_size,
    challenge: row.challenge,
    interest: row.interest,
    referrer: row.referrer,
  }));
}
