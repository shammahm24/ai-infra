import LeadForm from "./LeadForm";
import Section from "./Section";
import { site } from "@/lib/site";

const NEXT_STEPS = [
  "We read every submission and reply personally, usually within a few days.",
  "We ask how your infrastructure is designed today, and where the decisions actually get made.",
  "If it is a fit, we open early access or set up a design partner conversation.",
];

export default function Contact() {
  return (
    <Section
      id="contact"
      eyebrow="Contact"
      title="Request Early Access"
      description="Tell us about the infrastructure you run today. Early access is opening in stages, and design partner slots are limited."
    >
      <div className="grid gap-8 lg:grid-cols-12 lg:gap-12">
        <div className="lg:col-span-5">
          <h3 className="text-[0.6875rem] font-semibold uppercase tracking-[0.16em] text-ink-mute">
            What happens next
          </h3>
          <ol className="mt-5 space-y-4">
            {NEXT_STEPS.map((step, index) => (
              <li key={step} className="flex gap-3.5">
                <span className="mt-[3px] text-[0.6875rem] font-semibold tracking-[0.14em] text-burgundy">
                  {String(index + 1).padStart(2, "0")}
                </span>
                <span className="text-[0.8125rem] text-ink-soft">{step}</span>
              </li>
            ))}
          </ol>

          <div className="mt-8 border-t border-ink/8 pt-6">
            <p className="text-[0.8125rem] text-ink-soft">
              Prefer email? Write to{" "}
              <a
                href={`mailto:${site.contactEmail}`}
                className="text-burgundy transition-colors hover:text-burgundy-deep"
              >
                {site.contactEmail}
              </a>
              .
            </p>
          </div>
        </div>

        <div className="lg:col-span-7">
          <LeadForm />
        </div>
      </div>
    </Section>
  );
}
