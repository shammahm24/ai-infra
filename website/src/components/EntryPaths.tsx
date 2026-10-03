import Section from "./Section";

const PATHS = [
  {
    title: "A new application",
    body: "Connect the repository and start from a clean design. ArchitectureOS works from the application outward, so the infrastructure is derived from what your system actually needs.",
  },
  {
    title: "Infrastructure you already run",
    body: "Start from your Terraform or CDK. We build the design from what exists, so the next change is made against a model rather than a guess.",
  },
  {
    title: "No infrastructure as code",
    body: "If none exists, we assess the running system and produce the documentation for it. From that point on, the architecture is traceable.",
  },
];

export default function EntryPaths() {
  return (
    <Section
      id="paths"
      eyebrow="Two ways in"
      title="Start Where You Are"
      description="Most teams arrive with something already running. You do not need a greenfield project or a clean slate to begin."
    >
      <div className="grid gap-4 lg:grid-cols-3">
        {PATHS.map((path, index) => (
          <article key={path.title} className="card p-5 sm:p-6">
            <span className="text-[0.6875rem] font-semibold tracking-[0.14em] text-burgundy">
              {String(index + 1).padStart(2, "0")}
            </span>
            <h3 className="mt-3 text-[0.9375rem] text-ink">{path.title}</h3>
            <p className="mt-2 text-[0.8125rem] text-ink-soft">{path.body}</p>
          </article>
        ))}
      </div>
    </Section>
  );
}
