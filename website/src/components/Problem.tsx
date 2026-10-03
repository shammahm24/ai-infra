import Section from "./Section";

const PROBLEMS = [
  {
    title: "The design is never written down",
    body: "It exists as a mix of console state, Terraform, and the memory of whoever made the last change.",
  },
  {
    title: "Cost is discovered, not planned",
    body: "You learn what the architecture costs from the invoice, months after the decisions were made.",
  },
  {
    title: "Lock-in is accidental",
    body: "Provider-specific choices accumulate one at a time, until moving anything becomes impractical.",
  },
  {
    title: "There is no architect",
    body: "The decisions a solutions architect would make are made by whoever happens to be on call.",
  },
  {
    title: "Deployment is a leap",
    body: "Infrastructure changes are applied without knowing the cost, or the blast radius, in advance.",
  },
  {
    title: "The reasoning is tacit",
    body: "Why the infrastructure looks the way it does lives in a few people's heads, and leaves when they do.",
  },
];

export default function Problem() {
  return (
    <Section
      id="problems"
      eyebrow="The problem"
      title="Infrastructure Gets Decided, Not Designed"
      description="Most teams provision infrastructure reactively. A service needs a database, so one appears. Latency becomes a problem, so a cache is added. No single decision is wrong — but nobody chose the architecture, so nobody can explain it, price it, or change it safely."
    >
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {PROBLEMS.map((problem, index) => (
          <article key={problem.title} className="card p-5">
            <span className="text-[0.6875rem] font-semibold tracking-[0.14em] text-burgundy">
              {String(index + 1).padStart(2, "0")}
            </span>
            <h3 className="mt-3 text-[0.9375rem] text-ink">{problem.title}</h3>
            <p className="mt-2 text-[0.8125rem] text-ink-soft">{problem.body}</p>
          </article>
        ))}
      </div>
    </Section>
  );
}
