import Section from "./Section";

const PHASES = [
  {
    title: "Design",
    body: "Capture architecture decisions while they are still being made, not after the fact.",
  },
  {
    title: "Deployment",
    body: "Generate deployment-aware recommendations grounded in the system as it actually stands.",
  },
  {
    title: "Operations",
    body: "Understand the impact of a change before it is applied, not during the incident.",
  },
  {
    title: "Governance",
    body: "Improve security and compliance visibility without a quarterly evidence scramble.",
  },
];

export default function Vision() {
  return (
    <Section
      eyebrow="Direction"
      title="From Design to Operations"
      description="The same model serves every stage of the lifecycle. Nothing has to be re-documented at the handoff."
    >
      <div className="relative">
        <div
          aria-hidden="true"
          className="absolute left-0 right-0 top-[7px] hidden h-px bg-gradient-to-r from-burgundy/35 via-sage/45 to-transparent lg:block"
        />

        <div className="grid gap-9 lg:grid-cols-4 lg:gap-8">
          {PHASES.map((phase) => (
            <div key={phase.title}>
              <span className="relative z-10 mb-5 block size-[15px] rounded-full border border-ink/20 bg-mist">
                <span className="absolute inset-[3px] rounded-full bg-burgundy" />
              </span>
              <h3 className="text-[0.9375rem] text-ink">{phase.title}</h3>
              <p className="mt-2 text-[0.8125rem] text-ink-soft">{phase.body}</p>
            </div>
          ))}
        </div>
      </div>
    </Section>
  );
}
