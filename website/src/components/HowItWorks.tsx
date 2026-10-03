import Section from "./Section";

type Phase = {
  index: string;
  title: string;
  summary: string;
  steps: string[];
};

const PHASES: Phase[] = [
  {
    index: "01",
    title: "Understand",
    summary:
      "Connect your repository. ArchitectureOS reads the application and asks about what it cannot infer.",
    steps: [
      "Connect your application repository",
      "Capture system and functional requirements through clarifying questions",
    ],
  },
  {
    index: "02",
    title: "Design",
    summary:
      "Up to three infrastructure designs, each with the tradeoffs named and the running cost estimated.",
    steps: [
      "Propose up to three designs across AWS and GCP, with tradeoffs, cost estimates and architecture diagrams",
      "You select the design that fits",
    ],
  },
  {
    index: "03",
    title: "Build and validate",
    summary:
      "Terraform for a test environment, stood up at small scale before anything reaches production.",
    steps: [
      "Generate Terraform for a test environment",
      "Add environment variables, held in your cloud's secret manager",
      "Stand up a small-scale environment to prove the workflow",
      "Generate production Terraform only after you approve",
    ],
  },
  {
    index: "04",
    title: "Operate",
    summary: "Deploy, then keep the design and the Terraform current as the system changes.",
    steps: [
      "Deploy the production build",
      "Continuously track architecture status and update the design and Terraform as the system evolves",
    ],
  },
];

export default function HowItWorks() {
  return (
    <Section
      id="how-it-works"
      eyebrow="How it works"
      title="From Repository to Running Infrastructure"
      description="Four phases. The last one never stops."
    >
      <ol className="grid gap-4 md:grid-cols-2">
        {PHASES.map((phase) => (
          <li key={phase.index} className="card p-5 sm:p-6">
            <div className="flex items-baseline gap-3">
              <span className="text-[0.6875rem] font-semibold tracking-[0.14em] text-burgundy">
                {phase.index}
              </span>
              <h3 className="text-[0.9375rem] text-ink">{phase.title}</h3>
            </div>

            <p className="mt-3 text-[0.8125rem] text-ink-soft">{phase.summary}</p>

            <ol className="mt-4 space-y-2 border-t border-ink/8 pt-4">
              {phase.steps.map((step, index) => (
                <li key={step} className="flex gap-2.5 text-[0.8125rem] text-ink-soft">
                  <span className="shrink-0 pt-px text-[0.6875rem] tabular-nums text-ink-mute">
                    {String(index + 1).padStart(2, "0")}
                  </span>
                  <span className="min-w-0">{step}</span>
                </li>
              ))}
            </ol>
          </li>
        ))}
      </ol>
    </Section>
  );
}
