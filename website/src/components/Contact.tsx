import LeadForm from "./LeadForm";
import Section from "./Section";
import { site } from "@/lib/site";

export default function Contact() {
  return (
    <Section
      id="contact"
      eyebrow="Early access"
      title="Help us make infrastructure setup simpler."
      description="We're looking for AWS-based engineering teams willing to test Infras OS on real applications and help shape the product."
    >
      <div className="grid gap-8 lg:grid-cols-12 lg:gap-12">
        <div className="lg:col-span-5">
          <p className="text-[0.9375rem] text-ink-soft">
            Tell us about your stack, your current infrastructure workflow, and the bottlenecks that
            slow you down.
          </p>

          <p className="mt-6 border-t border-ink/8 pt-6 text-[0.8125rem] text-ink-soft">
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

        <div className="lg:col-span-7">
          <LeadForm />
        </div>
      </div>
    </Section>
  );
}
