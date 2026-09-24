-- Lead capture table for the bredwood / ArchitectureOS marketing site.
-- The application also creates this table on first write; this file exists for
-- environments that provision the database ahead of the first submission.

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
