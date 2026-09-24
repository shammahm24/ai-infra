import Section from "./Section";

const PROBLEMS = [
  {
    title: "Drift happens by default",
    body: "The architecture diagram no longer matches production, and nobody notices until an incident or a review.",
  },
  {
    title: "Infrastructure outpaces documentation",
    body: "Infrastructure evolves faster than documentation, so the written record falls behind the running system.",
  },
  {
    title: "Onboarding takes months",
    body: "New engineers struggle to understand dependencies because that knowledge is scattered across tools and people.",
  },
  {
    title: "Reviews run on incomplete information",
    body: "Design reviews happen with incomplete information, so system-wide impact is assessed from memory.",
  },
  {
    title: "Compliance lacks visibility",
    body: "Security and compliance teams have no reliable view of the architecture, so every review becomes manual archaeology.",
  },
  {
    title: "Knowledge lives in people's heads",
    body: "Critical architecture knowledge sits with a handful of engineers, and leaves when they do.",
  },
];

export default function Problem() {
  return (
    <Section
      id="problems"
      eyebrow="The problem"
      title="Your Architecture Is Already Out of Date"
      description="Every engineering organisation accumulates the same six failures. They are not discipline problems, they are structural ones."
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
