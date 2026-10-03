import { site } from "@/lib/site";

type Stage = {
  step: string;
  title: string;
  detail: string;
  badge?: string;
};

const STAGES: Stage[] = [
  {
    step: "01",
    title: "Understand",
    detail: "Read the application from your repository, and ask about what it cannot infer.",
  },
  {
    step: "02",
    title: "Design",
    detail: "Up to three designs, with the tradeoffs named, the cost estimated, and diagrams.",
    badge: "You choose",
  },
  {
    step: "03",
    title: "Validate",
    detail: "Terraform for a test environment, stood up at small scale before it matters.",
  },
  {
    step: "04",
    title: "Production",
    detail: "Generated and deployed only once you approve.",
    badge: "Gated",
  },
  {
    step: "05",
    title: "Operate",
    detail: "The design and the Terraform stay current as the system changes.",
    badge: "Ongoing",
  },
];

/**
 * The product pipeline, top to bottom. Rendered as flow content rather than a
 * fixed-width graphic so it reflows on narrow screens instead of widening the
 * page.
 */
export default function PipelineDiagram() {
  return (
    <figure className="card p-5 sm:p-6">
      <p className="eyebrow text-ink-mute">Repository to production</p>

      <div className="relative mt-5">
        <span
          aria-hidden="true"
          className="absolute bottom-3 left-[9px] top-3 w-px bg-gradient-to-b from-burgundy/45 via-ink/15 to-sage/60"
        />

        <ol className="space-y-5">
          {STAGES.map((stage) => (
            <li key={stage.step} className="flex gap-4">
              <span className="relative z-10 mt-0.5 grid size-5 shrink-0 place-items-center rounded-full border border-ink/15 bg-mist text-[0.5625rem] font-semibold text-burgundy">
                {stage.step}
              </span>

              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  <p className="text-[0.875rem] font-semibold text-ink">{stage.title}</p>
                  {stage.badge && (
                    <span className="chip py-0 px-1.5 text-[0.625rem]">{stage.badge}</span>
                  )}
                </div>
                <p className="mt-1 text-[0.75rem] text-ink-soft">{stage.detail}</p>
              </div>
            </li>
          ))}
        </ol>
      </div>

      <figcaption className="mt-5 border-t border-ink/8 pt-4 text-[0.75rem] text-ink-mute">
        Operate feeds back into design. That loop is what keeps{" "}
        {site.product} accurate rather than aspirational.
      </figcaption>
    </figure>
  );
}
