import Link from "next/link";
import Section from "./Section";

const STEPS = [
  {
    index: "01",
    title: "Analyze your application",
    body: "Identify infrastructure requirements from your code.",
  },
  {
    index: "02",
    title: "Generate configurations",
    body: "Create configurations for the relevant AWS services.",
  },
  {
    index: "03",
    title: "Review and run",
    body: "Inspect the output and execute the required commands.",
  },
];

export default function HowItWorks() {
  return (
    <Section
      id="how-it-works"
      eyebrow="How it works"
      title="From application code to infrastructure configurations."
    >
      <ol className="grid gap-4 sm:grid-cols-3">
        {STEPS.map((step) => (
          <li key={step.index} className="card p-5 sm:p-6">
            <span className="text-[0.6875rem] font-semibold tracking-[0.14em] text-burgundy">
              {step.index}
            </span>
            <h3 className="mt-3 text-[0.9375rem] text-ink">{step.title}</h3>
            <p className="mt-2 text-[0.8125rem] text-ink-soft">{step.body}</p>
          </li>
        ))}
      </ol>

      <div className="mt-8">
        <Link href="/?interest=early-access#contact" className="btn btn-primary">
          Apply for Early Access
        </Link>
      </div>
    </Section>
  );
}
