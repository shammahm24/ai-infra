import Section from "./Section";
import { ArrowIcon } from "./icons";

type Step = {
  index: string;
  title: string;
  body: string;
  chips?: string[];
  list?: string[];
};

const STEPS: Step[] = [
  {
    index: "01",
    title: "Connect Infrastructure",
    body: "Point ArchitectureOS at the systems you already run. Read-only, no agents to operate.",
    chips: ["AWS", "Azure", "GCP", "Kubernetes", "Terraform", "GitHub"],
  },
  {
    index: "02",
    title: "Build Architecture Graph",
    body: "ArchitectureOS creates a continuously updated model of:",
    chips: ["Services", "Databases", "Queues", "APIs", "Infrastructure", "Ownership", "Dependencies"],
  },
  {
    index: "03",
    title: "Detect Drift",
    body: "Identify differences between:",
    list: ["Intended architecture", "Infrastructure definitions", "Production reality"],
  },
  {
    index: "04",
    title: "Maintain Synchronization",
    body: "Continuously update architectural understanding as systems evolve, rather than asking engineers to remember to do it.",
  },
];

export default function HowItWorks() {
  return (
    <Section
      id="how-it-works"
      eyebrow="How it works"
      title="From Connection to Continuously Accurate"
      description="Four steps, and the last one never stops running."
    >
      <ol className="grid gap-4 md:grid-cols-2">
        {STEPS.map((step) => (
          <li key={step.index} className="card p-5 sm:p-6">
            <div className="flex items-baseline gap-3">
              <span className="text-[0.6875rem] font-semibold tracking-[0.14em] text-burgundy">
                {step.index}
              </span>
              <h3 className="text-[0.9375rem] text-ink">{step.title}</h3>
            </div>

            <p className="mt-3 text-[0.8125rem] text-ink-soft">{step.body}</p>

            {step.chips && (
              <div className="mt-4 flex flex-wrap gap-1.5">
                {step.chips.map((chip) => (
                  <span key={chip} className="chip">
                    {chip}
                  </span>
                ))}
              </div>
            )}

            {step.list && (
              <ul className="mt-4 space-y-2">
                {step.list.map((item) => (
                  <li key={item} className="flex items-center gap-2 text-[0.8125rem] text-ink-soft">
                    <ArrowIcon className="size-3 text-sage" />
                    {item}
                  </li>
                ))}
              </ul>
            )}
          </li>
        ))}
      </ol>
    </Section>
  );
}
