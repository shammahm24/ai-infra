import Section from "./Section";

const PROBLEMS = [
  {
    title: "Manual configuration",
    body: "Infrastructure definitions consume valuable engineering time.",
  },
  {
    title: "AWS complexity",
    body: "Identifying and connecting services adds friction.",
  },
  {
    title: "Inconsistent environments",
    body: "Different infrastructure approaches can complicate testing and collaboration.",
  },
];

export default function Problem() {
  return (
    <Section
      id="problems"
      eyebrow="The problem"
      title="Your engineers should be building products, not repeatedly rebuilding infrastructure."
    >
      <div className="grid gap-4 sm:grid-cols-3">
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

      <p className="mt-8 max-w-2xl text-[0.9375rem] text-ink">
        Infras OS aims to reduce this friction so your team can focus on shipping.
      </p>
    </Section>
  );
}
