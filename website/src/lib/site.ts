/**
 * Single source of truth for site-level branding and navigation.
 * The brand is currently the domain name and is expected to change; keeping it
 * here means the rename is a one-line edit.
 */
export const site = {
  brand: "bredwood",
  brandSuffix: ".com",
  product: "ArchitectureOS",
  category: "Agentic DevOps",
  tagline: "Agentic DevOps for multi-cloud infrastructure.",
  /** Short, for metadata and index cards. */
  description:
    "ArchitectureOS designs, deploys and maintains your cloud infrastructure. Connect your repository, choose between costed designs, and get Terraform you own.",
  /** Long, for the hero. */
  heroSubheadline:
    "Connect your repository. ArchitectureOS learns how your application works, proposes up to three infrastructure designs with the tradeoffs named and the running cost estimated, then generates, deploys and maintains the Terraform across AWS and GCP.",
  url: (process.env.NEXT_PUBLIC_SITE_URL ?? "https://bredwood.com").replace(/\/$/, ""),
  contactEmail: process.env.NEXT_PUBLIC_CONTACT_EMAIL ?? "hello@bredwood.com",
} as const;

export const nav = [
  { label: "Problems", href: "/#problems" },
  { label: "How It Works", href: "/#how-it-works" },
  { label: "Multi-Cloud", href: "/#multi-cloud" },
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
