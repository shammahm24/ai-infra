import Section from "./Section";
import { CheckIcon } from "./icons";

const CONNECTS = [
  "architecture decisions",
  "infrastructure definitions",
  "cloud resources",
  "deployments",
  "operational data",
];

const OUTCOMES = [
  "Accurate architecture visibility",
  "Faster onboarding",
  "Better change reviews",
  "Reduced operational risk",
  "Improved compliance readiness",
];

export default function Solution() {
  return (
    <Section
      id="product"
      eyebrow="The product"
      title="One System of Record for Architecture"
      description="ArchitectureOS continuously connects architecture decisions, infrastructure definitions, cloud resources, deployments, and operational data."
    >
      <div className="card p-6 sm:p-7">
        <p className="eyebrow text-ink-mute">Continuously connected</p>

        <div className="mt-5 flex flex-wrap gap-2">
          {CONNECTS.map((item) => (
            <span key={item} className="chip">
              {item}
            </span>
          ))}
        </div>

        <div className="mt-5 flex items-center gap-3">
          <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true" className="text-ink-mute">
            <path
              d="M8 1.5 V13 M3.2 8.6 L8 13.4 L12.8 8.6"
              stroke="currentColor"
              strokeWidth="1.2"
            />
          </svg>
          <span className="chip border-burgundy/35 bg-burgundy/5 font-semibold text-burgundy">
            one architecture model
          </span>
        </div>
      </div>

      <div className="mt-10">
        <h3 className="text-[0.6875rem] font-semibold uppercase tracking-[0.16em] text-ink-mute">
          Outcome
        </h3>
        <ul className="mt-5 grid gap-x-8 gap-y-3.5 sm:grid-cols-2 lg:grid-cols-3">
          {OUTCOMES.map((outcome) => (
            <li key={outcome} className="flex items-start gap-2.5">
              <CheckIcon className="mt-[3px] size-3.5 text-sage" />
              <span className="text-[0.875rem] text-ink">{outcome}</span>
            </li>
          ))}
        </ul>
      </div>
    </Section>
  );
}
