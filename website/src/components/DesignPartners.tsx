import Link from "next/link";
import Section from "./Section";
import { CheckIcon } from "./icons";

const BENEFITS = [
  "Direct influence on the roadmap",
  "Founder access",
  "Early product access",
  "Preferred pricing",
];

export default function DesignPartners() {
  return (
    <Section
      id="design-partners"
      eyebrow="Design partner program"
      title="The Architect Your Team Doesn't Have"
      description="We are working closely with a small number of teams to define how infrastructure gets designed, deployed and maintained. Design partners shape what we build first."
    >
      <div className="card p-6 sm:p-8">
        <div className="grid gap-9 lg:grid-cols-2 lg:items-center lg:gap-12">
          <div>
            <p className="eyebrow text-ink-mute">What partners receive</p>
            <ul className="mt-5 grid gap-3.5 sm:grid-cols-2">
              {BENEFITS.map((benefit) => (
                <li key={benefit} className="flex items-start gap-2.5">
                  <CheckIcon className="mt-[3px] size-3.5 text-sage" />
                  <span className="text-[0.875rem] text-ink">{benefit}</span>
                </li>
              ))}
            </ul>
          </div>

          <div className="lg:border-l lg:border-ink/8 lg:pl-12">
            <p className="text-[0.875rem] text-ink-soft">
              We are looking for teams running real production infrastructure — a Terraform estate,
              more than one environment, and architecture decisions that currently rest with one or
              two people.
            </p>
            <Link
              href="/?interest=design-partner#contact"
              className="btn btn-primary mt-6 w-full sm:w-auto"
            >
              Apply for Design Partner Program
            </Link>
            <p className="mt-3 text-[0.75rem] text-ink-mute">
              A few conversations, no obligation, no commitment to buy.
            </p>
          </div>
        </div>
      </div>
    </Section>
  );
}
