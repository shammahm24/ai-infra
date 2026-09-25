/**
 * Single source of truth for site-level branding and navigation.
 * The brand is currently the domain name and is expected to change; keeping it
 * here means the rename is a one-line edit.
 */
export const site = {
  brand: "bredwood",
  brandSuffix: ".com",
  product: "ArchitectureOS",
  tagline: "The architecture operating system for engineering teams.",
  description:
    "ArchitectureOS continuously synchronizes architecture, infrastructure, deployment configuration, and production reality so engineering teams always understand how their systems actually work.",
  url: (process.env.NEXT_PUBLIC_SITE_URL ?? "https://bredwood.com").replace(/\/$/, ""),
  contactEmail: process.env.NEXT_PUBLIC_CONTACT_EMAIL ?? "hello@bredwood.com",
} as const;

export const nav = [
  { label: "Product", href: "/#product" },
  { label: "Problems", href: "/#problems" },
  { label: "How It Works", href: "/#how-it-works" },
  { label: "Blog", href: "/blog" },
  { label: "Design Partners", href: "/#design-partners" },
  { label: "About", href: "/#about" },
  { label: "Contact", href: "/#contact" },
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
