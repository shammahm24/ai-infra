"use client";

import { useEffect, useState, type ChangeEvent, type ReactNode } from "react";
import { capture } from "@/lib/analytics";
import { interestLabels, type Interest } from "@/lib/site";
import { CheckIcon } from "./icons";

const TEAM_SIZES = ["1-20", "21-100", "101-500", "501-1000", "1000+"];

const FIELDS = {
  name: "",
  company: "",
  role: "",
  teamSize: "",
  challenge: "",
  email: "",
};

type FieldName = keyof typeof FIELDS;
type Status = "idle" | "submitting" | "success" | "error";

type ApiResponse = {
  ok?: boolean;
  error?: string;
  errors?: Record<string, string>;
  confirmationSent?: boolean;
};

function Field({
  id,
  label,
  error,
  children,
  className = "",
}: {
  id: FieldName;
  label: string;
  error?: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <div className={className}>
      <label htmlFor={id} className="field-label">
        {label}
      </label>
      {children}
      {error && <p className="mt-1.5 text-[0.75rem] text-burgundy">{error}</p>}
    </div>
  );
}

export default function LeadForm() {
  const [values, setValues] = useState(FIELDS);
  const [interest, setInterest] = useState<Interest>("early-access");
  const [status, setStatus] = useState<Status>("idle");
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [confirmationSent, setConfirmationSent] = useState(false);

  // The hero and design-partner CTAs preselect their intent via ?interest=
  useEffect(() => {
    const requested = new URLSearchParams(window.location.search).get("interest");
    if (requested === "design-partner" || requested === "early-access") {
      setInterest(requested);
    }
  }, []);

  function update(field: FieldName) {
    return (event: ChangeEvent<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement>) => {
      const { value } = event.target;
      setValues((current) => ({ ...current, [field]: value }));
    };
  }

  async function handleSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setStatus("submitting");
    setError(null);
    setFieldErrors({});

    // Read the honeypot straight from the form; it is not part of component state.
    const honeypot = new FormData(event.currentTarget).get("website");

    try {
      const response = await fetch("/api/leads", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ...values, interest, website: String(honeypot ?? "") }),
      });

      const data = (await response.json().catch(() => ({}))) as ApiResponse;

      if (!response.ok || !data.ok) {
        setFieldErrors(data.errors ?? {});
        setError(data.error ?? "Something went wrong. Please try again.");
        setStatus("error");
        capture("lead_submit_failed", { interest, status: response.status });
        return;
      }

      setConfirmationSent(Boolean(data.confirmationSent));
      setStatus("success");
      capture("lead_submitted", { interest, team_size: values.teamSize });
    } catch {
      setError("We could not reach the server. Please check your connection and try again.");
      setStatus("error");
      capture("lead_submit_failed", { interest, status: "network_error" });
    }
  }

  if (status === "success") {
    return (
      <div className="card p-6 sm:p-8" role="status" aria-live="polite">
        <div className="flex items-center gap-3">
          <span className="grid size-7 shrink-0 place-items-center rounded-full bg-sage/15 text-sage-deep">
            <CheckIcon className="size-4" />
          </span>
          <h3 className="text-[1.0625rem] text-ink">You&rsquo;re signed up</h3>
        </div>

        <p className="mt-4 text-[0.875rem] text-ink-soft">
          {interest === "design-partner"
            ? "Your design partner application is with us."
            : "Your early access request is recorded."}{" "}
          {confirmationSent ? (
            <>
              A confirmation email is on its way to <span className="text-ink">{values.email}</span>.
              If it has not arrived in a few minutes, check your spam folder.
            </>
          ) : (
            <>We will be in touch at {values.email} shortly.</>
          )}
        </p>

        <p className="mt-4 text-[0.8125rem] text-ink-mute">
          We reply personally. No drip campaign, no automated sequence.
        </p>
      </div>
    );
  }

  const busy = status === "submitting";

  return (
    <form onSubmit={handleSubmit} className="card relative p-6 sm:p-8">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h3 className="text-[1.0625rem] text-ink">Request early access</h3>
        <span className="chip border-burgundy/30 bg-burgundy/5 text-burgundy">
          {interestLabels[interest]}
        </span>
      </div>

      <p className="mt-3 text-[0.8125rem] text-ink-soft">
        Tell us what you are dealing with. It directly shapes what we build next.
      </p>

      <div className="mt-6 grid gap-4 sm:grid-cols-2">
        <Field id="name" label="Name" error={fieldErrors.name}>
          <input
            id="name"
            name="name"
            type="text"
            required
            autoComplete="name"
            className="field"
            value={values.name}
            onChange={update("name")}
          />
        </Field>

        <Field id="company" label="Company" error={fieldErrors.company}>
          <input
            id="company"
            name="company"
            type="text"
            required
            autoComplete="organization"
            className="field"
            value={values.company}
            onChange={update("company")}
          />
        </Field>

        <Field id="role" label="Role" error={fieldErrors.role}>
          <input
            id="role"
            name="role"
            type="text"
            required
            autoComplete="organization-title"
            placeholder="VP Engineering"
            className="field"
            value={values.role}
            onChange={update("role")}
          />
        </Field>

        <Field id="teamSize" label="Team size" error={fieldErrors.teamSize}>
          <select
            id="teamSize"
            name="teamSize"
            required
            className="field"
            value={values.teamSize}
            onChange={update("teamSize")}
          >
            <option value="" disabled>
              Select team size
            </option>
            {TEAM_SIZES.map((size) => (
              <option key={size} value={size}>
                {size} engineers
              </option>
            ))}
          </select>
        </Field>

        <Field
          id="challenge"
          label="Biggest architecture challenge"
          error={fieldErrors.challenge}
          className="sm:col-span-2"
        >
          <textarea
            id="challenge"
            name="challenge"
            required
            rows={4}
            placeholder="Where does your architecture knowledge break down today?"
            className="field resize-y"
            value={values.challenge}
            onChange={update("challenge")}
          />
        </Field>

        <Field id="email" label="Email" error={fieldErrors.email} className="sm:col-span-2">
          <input
            id="email"
            name="email"
            type="email"
            required
            autoComplete="email"
            className="field"
            value={values.email}
            onChange={update("email")}
          />
        </Field>
      </div>

      {/* Honeypot: hidden from people, filled by bots. */}
      <div className="absolute -left-[9999px]" aria-hidden="true">
        <label htmlFor="website">Website</label>
        <input id="website" name="website" type="text" tabIndex={-1} autoComplete="off" />
      </div>

      <button type="submit" disabled={busy} className="btn btn-primary mt-6 w-full disabled:opacity-60 sm:w-auto">
        {busy ? "Sending…" : "Request Early Access"}
      </button>

      <p className="mt-3 text-[0.75rem] text-ink-mute">
        We use your details to contact you about early access. Nothing else.
      </p>

      {error && (
        <p role="alert" className="mt-3 text-[0.8125rem] text-burgundy">
          {error}
        </p>
      )}
    </form>
  );
}
