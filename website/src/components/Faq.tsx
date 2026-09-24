import Section from "./Section";

const QUESTIONS = [
  {
    question: "Is this a diagramming tool?",
    answer:
      "No. ArchitectureOS focuses on maintaining an accurate understanding of architecture as systems evolve. A diagram is one possible view of that model, never the source of it.",
  },
  {
    question: "Does it replace Terraform?",
    answer:
      "No. It complements infrastructure tooling by understanding relationships and system behaviour. Your Terraform, Kubernetes manifests and cloud resources stay exactly where they are.",
  },
  {
    question: "Which cloud providers are supported?",
    answer:
      "Initially AWS, with future support for Azure and GCP. Kubernetes and Terraform are supported from the start because that is where most of the drift originates.",
  },
  {
    question: "Is this for startups?",
    answer:
      "The initial focus is engineering organizations managing complex production environments. If your architecture fits on one whiteboard, you do not need this yet.",
  },
];

export default function Faq() {
  return (
    <Section eyebrow="FAQ" title="Questions We Get Asked">
      <div className="max-w-3xl divide-y divide-ink/8 border-y border-ink/8">
        {QUESTIONS.map((item) => (
          <details key={item.question} className="group">
            <summary className="flex cursor-pointer list-none items-center justify-between gap-6 py-5 [&::-webkit-details-marker]:hidden">
              <span className="text-[0.9375rem] font-semibold text-ink">{item.question}</span>
              <svg
                width="14"
                height="14"
                viewBox="0 0 14 14"
                fill="none"
                aria-hidden="true"
                className="shrink-0 text-burgundy transition-transform duration-200 group-open:rotate-45"
              >
                <path d="M7 1.5 V12.5 M1.5 7 H12.5" stroke="currentColor" strokeWidth="1.4" />
              </svg>
            </summary>
            <p className="pb-5 pr-10 text-[0.8125rem] text-ink-soft">{item.answer}</p>
          </details>
        ))}
      </div>
    </Section>
  );
}
