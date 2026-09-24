import type { ReactNode } from "react";

type SectionProps = {
  id?: string;
  eyebrow?: string;
  title?: string;
  description?: ReactNode;
  children: ReactNode;
  className?: string;
  /** Sub-pages lead with an h1; the landing page leads with the hero h1. */
  headingLevel?: "h1" | "h2";
};

export default function Section({
  id,
  eyebrow,
  title,
  description,
  children,
  className = "",
  headingLevel = "h2",
}: SectionProps) {
  const hasHeader = Boolean(eyebrow || title || description);
  const Heading = headingLevel;

  return (
    <section id={id} className={`relative z-10 scroll-mt-24 py-16 sm:py-20 ${className}`}>
      <div className="shell">
        {hasHeader && (
          <header className="max-w-3xl">
            {eyebrow && <p className="eyebrow text-burgundy">{eyebrow}</p>}
            {title && (
              <Heading className="mt-3 text-balance text-[1.55rem] text-ink sm:text-[2rem]">
                {title}
              </Heading>
            )}
            {description && (
              <p className="mt-4 text-[0.9375rem] text-ink-soft">{description}</p>
            )}
          </header>
        )}

        <div className={hasHeader ? "mt-10 sm:mt-12" : ""}>{children}</div>
      </div>
    </section>
  );
}
