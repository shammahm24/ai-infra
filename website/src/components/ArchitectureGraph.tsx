const BOX_W = 170;
const BOX_H = 30;
const COLUMN_X = [20, 235, 450];
const SOURCE_Y = 26;
const OBSERVED_Y = 250;

const MODEL = { x: 110, y: 122, w: 420, h: 62 };

/** Fan the connectors from one row into the model row. */
const TOP_TARGETS = [150, 320, 490];

const DECLARED = ["terraform state", "kubernetes manifests", "service catalog"];
const OBSERVED = ["cloud resources", "deployments", "runtime telemetry"];

function link(x1: number, y1: number, x2: number, y2: number): string {
  const mid = (y1 + y2) / 2;
  return `M ${x1} ${y1} C ${x1} ${mid}, ${x2} ${mid}, ${x2} ${y2}`;
}

function Node({
  label,
  x,
  y,
  accent,
}: {
  label: string;
  x: number;
  y: number;
  accent: "declared" | "observed";
}) {
  const stroke = accent === "declared" ? "text-burgundy" : "text-sage";

  return (
    <g className={stroke}>
      <rect
        x={x}
        y={y}
        width={BOX_W}
        height={BOX_H}
        rx={7}
        fill="rgba(255,255,255,0.85)"
        stroke="currentColor"
        strokeOpacity={0.28}
      />
      <circle cx={x + 13} cy={y + BOX_H / 2} r={2.1} fill="currentColor" fillOpacity={0.85} />
      <text
        x={x + 23}
        y={y + BOX_H / 2}
        dominantBaseline="central"
        fontSize={10.5}
        fill="#0a0a0b"
      >
        {label}
      </text>
    </g>
  );
}

/**
 * Dependency-map style diagram: the two places architectural truth comes from
 * (declared intent and observed reality) reconciled into one maintained model.
 */
export default function ArchitectureGraph() {
  return (
    <figure className="card p-5 sm:p-6">
      <div className="overflow-x-auto">
        <svg
          viewBox="0 0 640 312"
          role="img"
          aria-labelledby="architecture-graph-title"
          className="h-auto w-full min-w-[520px] font-mono"
        >
          <title id="architecture-graph-title">
            Declared intent and observed production reality reconciled into one architecture model
          </title>

          <text
            x={20}
            y={14}
            fontSize={10}
            letterSpacing={1.5}
            fill="#6b6b73"
          >
            DECLARED INTENT
          </text>

          {DECLARED.map((label, index) => (
            <Node key={label} label={label} x={COLUMN_X[index]} y={SOURCE_Y} accent="declared" />
          ))}

          <g className="text-burgundy">
            {DECLARED.map((_label, index) => (
              <path
                key={`declared-link-${index}`}
                d={link(
                  COLUMN_X[index] + BOX_W / 2,
                  SOURCE_Y + BOX_H,
                  TOP_TARGETS[index],
                  MODEL.y,
                )}
                fill="none"
                stroke="currentColor"
                strokeOpacity={0.34}
                strokeWidth={1.2}
              />
            ))}
          </g>

          <g className="text-sage">
            {OBSERVED.map((_label, index) => (
              <path
                key={`observed-link-${index}`}
                d={link(
                  TOP_TARGETS[index],
                  MODEL.y + MODEL.h,
                  COLUMN_X[index] + BOX_W / 2,
                  OBSERVED_Y,
                )}
                fill="none"
                stroke="currentColor"
                strokeOpacity={0.42}
                strokeWidth={1.2}
              />
            ))}
          </g>

          <rect
            x={MODEL.x}
            y={MODEL.y}
            width={MODEL.w}
            height={MODEL.h}
            rx={9}
            fill="rgba(255,255,255,0.95)"
            stroke="rgba(10,10,11,0.16)"
          />
          <rect
            x={MODEL.x}
            y={MODEL.y}
            width={3}
            height={MODEL.h}
            rx={1.5}
            fill="#7a1c2e"
          />

          <text x={MODEL.x + 22} y={MODEL.y + 24} fontSize={12.5} fontWeight={700} fill="#0a0a0b">
            architecture model
          </text>

          <text x={MODEL.x + 22} y={MODEL.y + 44} fontSize={9.5} fill="#6b6b73">
            services · databases · queues · APIs · dependencies · ownership
          </text>

          <g className="text-sage">
            <circle
              className="sync-pulse"
              cx={MODEL.x + MODEL.w - 92}
              cy={MODEL.y + 21}
              r={3}
              fill="currentColor"
              fillOpacity={0.4}
            />
            <circle cx={MODEL.x + MODEL.w - 92} cy={MODEL.y + 21} r={3} fill="currentColor" />
            <text
              x={MODEL.x + MODEL.w - 18}
              y={MODEL.y + 21}
              textAnchor="end"
              dominantBaseline="central"
              fontSize={10.5}
              fill="currentColor"
            >
              synchronized
            </text>
          </g>

          {OBSERVED.map((label, index) => (
            <Node
              key={label}
              label={label}
              x={COLUMN_X[index]}
              y={OBSERVED_Y}
              accent="observed"
            />
          ))}

          <text x={20} y={296} fontSize={10} letterSpacing={1.5} fill="#6b6b73">
            OBSERVED REALITY
          </text>
        </svg>
      </div>

      <figcaption className="mt-4 text-[0.75rem] text-ink-mute">
        Reconciliation runs continuously, so the model reflects what is running.
      </figcaption>
    </figure>
  );
}
