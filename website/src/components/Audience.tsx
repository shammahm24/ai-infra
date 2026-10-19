import Section from "./Section";
import { CheckIcon } from "./icons";

const CRITERIA = [
  "Have 5–30 engineers.",
  "Build on AWS.",
  "Lack a dedicated platform engineering team.",
  "Want to reduce repetitive infrastructure work.",
  "Need to get applications and test environments running faster.",
];

export default function Audience() {
  return (
    <Section
      id="audience"
      eyebrow="Who it's for"
      title="Built for growing engineering teams."
      description="Infras OS is being developed for teams that:"
    >
      <ul className="grid gap-3 sm:grid-cols-2">
        {CRITERIA.map((item) => (
          <li key={item} className="card flex items-start gap-2.5 p-4">
            <CheckIcon className="mt-[3px] size-3.5 shrink-0 text-sage" />
            <span className="text-[0.875rem] text-ink">{item}</span>
          </li>
        ))}
      </ul>
    </Section>
  );
}
