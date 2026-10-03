import Link from "next/link";
import Section from "./Section";

const POINTS = [
  {
    title: "AWS infrastructure",
    body: "Designing, provisioning and operating production workloads on AWS.",
  },
  {
    title: "Large-scale distributed systems",
    body: "Building and running systems where partial failure is the normal case.",
  },
  {
    title: "Platform engineering",
    body: "Owning the pipelines, tooling and guardrails that other engineers build on.",
  },
  {
    title: "Cloud networking",
    body: "VPC design, routing, service meshes, and the debugging that follows.",
  },
  {
    title: "Startup execution",
    body: "Shipping products from first commit through to paying customers.",
  },
];

export default function Founder() {
  return (
    <Section
      id="about"
      eyebrow="About"
      title="Built by Engineers Who Have Operated at Scale"
      description="ArchitectureOS is built by engineers who have designed, deployed and operated production infrastructure. Every problem on this page is one we hit first-hand, repeatedly, and found no durable answer for."
    >
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {POINTS.map((point) => (
          <article key={point.title} className="card p-5">
            <h3 className="text-[0.9375rem] text-ink">{point.title}</h3>
            <p className="mt-2 text-[0.8125rem] text-ink-soft">{point.body}</p>
          </article>
        ))}

        <article className="card p-5">
          <h3 className="text-[0.9375rem] text-ink">Building in the open</h3>
          <p className="mt-2 text-[0.8125rem] text-ink-soft">
            We publish our thinking on architecture drift and dependency mapping as we go.
          </p>
          <Link
            href="/blog"
            className="mt-3 inline-block text-[0.8125rem] text-burgundy transition-colors hover:text-burgundy-deep"
          >
            Read the blog &rarr;
          </Link>
        </article>
      </div>
    </Section>
  );
}
