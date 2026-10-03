import Section from "./Section";

const CONTROLS = [
  {
    title: "Read-only to begin",
    body: "Write access is granted explicitly, scoped to what a step requires, and revocable at any time.",
  },
  {
    title: "Production is gated",
    body: "Nothing reaches production without your approval. Test environments can be created on demand and torn down.",
  },
  {
    title: "Your secrets stay in your cloud",
    body: "Environment variables are held in your provider's secret manager. They never persist on our platform.",
  },
  {
    title: "You own the output",
    body: "Infrastructure is delivered as Terraform in your accounts, under your own review and version control.",
  },
];

export default function TrustControl() {
  return (
    <Section
      id="trust"
      eyebrow="Trust and control"
      title="Access You Grant, Changes You Approve"
      description="A platform that provisions infrastructure asks for more than a dashboard does. These are the rules we design to."
    >
      <div className="grid gap-4 sm:grid-cols-2">
        {CONTROLS.map((control) => (
          <article key={control.title} className="card p-5 sm:p-6">
            <h3 className="text-[0.9375rem] text-ink">{control.title}</h3>
            <p className="mt-2 text-[0.8125rem] text-ink-soft">{control.body}</p>
          </article>
        ))}
      </div>
    </Section>
  );
}
