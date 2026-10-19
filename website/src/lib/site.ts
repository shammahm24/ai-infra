/**
 * Single source of truth for site-level branding and navigation.
 * The brand is currently the domain name and is expected to change; keeping it
 * here means the rename is a one-line edit.
 */
export const site = {
  brand: "bredwood",
  brandSuffix: ".com",
  product: "Infras OS",
  category: "AWS infrastructure from application code",
  tagline: "Spend less time setting up infrastructure. Spend more time building your product.",
  /** Short, for metadata and index cards. */
  description:
    "Infras OS helps AWS-based engineering teams generate understandable, ready-to-run infrastructure configurations from their application code.",
  /** Long, for the hero. */
  heroSubheadline:
    "Spend less time manually piecing together infrastructure configurations. Infras OS helps growing engineering teams generate understandable, ready-to-run AWS infrastructure configurations from their application code.",
  url: (process.env.NEXT_PUBLIC_SITE_URL ?? "https://bredwood.com").replace(/\/$/, ""),
  contactEmail: process.env.NEXT_PUBLIC_CONTACT_EMAIL ?? "hello@bredwood.com",
} as const;

export const nav = [
  { label: "Problem", href: "/#problems" },
  { label: "How It Works", href: "/#how-it-works" },
  { label: "Who It's For", href: "/#audience" },
  { label: "Blog", href: "/blog" },
  { label: "Early Access", href: "/#contact" },
] as const;

/** Interest values understood by the lead capture form. */
export type Interest = "early-access" | "design-partner";

export const interestLabels: Record<Interest, string> = {
  "early-access": "Early access",
  "design-partner": "Design partner program",
};

export function isInterest(value: unknown): value is Interest {
  return value === "early-access" || value === "design-partner";
}
