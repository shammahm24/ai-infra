import Section from "./Section";

const POINTS = [
  {
    title: "One control plane",
    body: "Across your providers, so where a service runs is a design decision rather than an accident.",
  },
  {
    title: "AWS and GCP first",
    body: "Both supported from the start, with Azure to follow as access expands.",
  },
  {
    title: "Portable by design",
    body: "We favour managed services that exist on more than one provider. Where a service does not, we name the lock-in explicitly instead of hiding it.",
  },
  {
    title: "Your existing infrastructure counts",
    body: "What you already run is read and understood, so new infrastructure is designed alongside it rather than in isolation.",
  },
];

export default function MultiCloud() {
  return (
    <Section
      id="multi-cloud"
      eyebrow="Multi-cloud"
      title="Multi-Cloud, From the Start"
      description="Provider choice should follow from the architecture, not from whichever console was open when the decision was made."
    >
      <div className="card p-6 sm:p-8">
        <ul className="grid gap-x-8 gap-y-7 sm:grid-cols-2">
          {POINTS.map((point) => (
            <li key={point.title}>
              <h3 className="text-[0.9375rem] text-ink">{point.title}</h3>
              <p className="mt-2 text-[0.8125rem] text-ink-soft">{point.body}</p>
            </li>
          ))}
        </ul>

        <p className="mt-8 rounded-lg border border-burgundy/25 bg-burgundy/5 px-4 py-3 text-[0.8125rem] text-ink">
          <span className="font-semibold text-burgundy">Cost is a design input.</span> Every design
          states what it will cost to run before you build it.
        </p>
      </div>
    </Section>
  );
}
