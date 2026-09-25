import { isInterest } from "./site";
import type { Interest } from "./site";

export const TEAM_SIZES = ["1-20", "21-100", "101-500", "501-1000", "1000+"] as const;

const MAX_LENGTHS = {
  name: 120,
  email: 200,
  company: 160,
  role: 120,
  teamSize: 20,
  challenge: 2000,
} as const;

/** Order matters only for the order errors are produced in. */
const FIELD_ORDER = ["name", "company", "role", "teamSize", "challenge", "email"] as const;

export type LeadField = keyof typeof MAX_LENGTHS;

export type LeadDetails = Record<LeadField, string> & { interest: Interest };

export type ValidationResult =
  | { ok: true; details: LeadDetails }
  | { ok: false; errors: Record<string, string> };

export function isValidEmail(value: string): boolean {
  return /^[^\s@]+@[^\s@]+\.[^\s@]{2,}$/.test(value);
}

/**
 * Validates a lead capture submission. Unknown keys are ignored, and an
 * unrecognised `interest` falls back to early access rather than failing the
 * submission, since the field is an internal routing hint rather than a
 * user-supplied choice.
 */
export function validateLead(input: Record<string, unknown>): ValidationResult {
  const text = (key: string) => (typeof input[key] === "string" ? input[key].trim() : "");

  const details = {} as Record<LeadField, string>;
  const errors: Record<string, string> = {};

  for (const field of FIELD_ORDER) {
    const value = text(field);
    details[field] = value;

    if (!value) {
      errors[field] = "This field is required.";
    } else if (value.length > MAX_LENGTHS[field]) {
      errors[field] = `Please keep this under ${MAX_LENGTHS[field]} characters.`;
    }
  }

  if (details.email && !errors.email && !isValidEmail(details.email)) {
    errors.email = "Enter a valid email address.";
  }

  if (
    details.teamSize &&
    !errors.teamSize &&
    !(TEAM_SIZES as readonly string[]).includes(details.teamSize)
  ) {
    errors.teamSize = "Choose a team size from the list.";
  }

  if (Object.keys(errors).length > 0) return { ok: false, errors };

  const requestedInterest = text("interest");

  return {
    ok: true,
    details: {
      ...details,
      interest: isInterest(requestedInterest) ? requestedInterest : "early-access",
    },
  };
}
