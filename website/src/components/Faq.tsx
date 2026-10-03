import Section from "./Section";

const QUESTIONS = [
  {
    question: "Is this another AI Terraform generator?",
    answer:
      "No. Terraform is the output, not the product. The work is understanding the application, choosing between designs that fit it, and keeping the result correct as the system changes.",
  },
  {
    question: "Does it replace Terraform?",
    answer:
      "No. It writes the Terraform, and you keep it. Your existing tooling and workflows stay where they are.",
  },
  {
    question: "What access does it need?",
    answer:
      "Read-only to begin. Write access is granted explicitly, scoped to what a step requires, and revocable — you can remove it and we lose access.",
  },
  {
    question: "Where are my secrets stored?",
    answer:
      "In your cloud provider's secret manager. Environment variables never persist on our platform.",
  },
  {
    question: "Can it change production without me?",
    answer:
      "No. Production changes require your approval. Test environments can be created on demand, and torn down.",
  },
  {
    question: "Which cloud providers are supported?",
    answer:
      "AWS and GCP first, with Azure to follow. Access is opening in stages with design partners.",
  },
  {
    question: "I already have infrastructure. Where do I start?",
    answer:
      "From your Terraform or CDK. If you have no infrastructure as code at all, we assess the running system and produce the documentation, so everything is traceable from that point on.",
  },
  {
    question: "Who is this for?",
    answer:
      "Teams that have to make architecture decisions and also carry the pager — usually without a dedicated infrastructure or platform function. Early access is opening with a small number of design partners.",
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
