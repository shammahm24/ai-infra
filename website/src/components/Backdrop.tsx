const TINTS = {
  white:
    "radial-gradient(circle at 32% 28%, rgba(255,255,255,0.98), rgba(255,255,255,0.42) 58%, rgba(255,255,255,0) 74%)",
  sage: "radial-gradient(circle at 32% 28%, rgba(255,255,255,0.96), rgba(79,124,95,0.13) 60%, rgba(79,124,95,0) 76%)",
  burgundy:
    "radial-gradient(circle at 32% 28%, rgba(255,255,255,0.94), rgba(122,28,46,0.12) 60%, rgba(122,28,46,0) 76%)",
} as const;

type Bubble = {
  size: number;
  left: number;
  riseDuration: number;
  swayDuration: number;
  delay: number;
  opacity: number;
  tint: keyof typeof TINTS;
};

/**
 * Fixed and deterministic so server and client render identically and the
 * composition does not shift between builds.
 */
const BUBBLES: Bubble[] = [
  { size: 168, left: 4, riseDuration: 74, swayDuration: 21, delay: 16, opacity: 0.34, tint: "white" },
  { size: 96, left: 13, riseDuration: 58, swayDuration: 16, delay: 41, opacity: 0.4, tint: "sage" },
  { size: 132, left: 23, riseDuration: 88, swayDuration: 25, delay: 9, opacity: 0.28, tint: "white" },
  { size: 64, left: 31, riseDuration: 47, swayDuration: 13, delay: 27, opacity: 0.44, tint: "burgundy" },
  { size: 190, left: 41, riseDuration: 96, swayDuration: 28, delay: 52, opacity: 0.24, tint: "white" },
  { size: 78, left: 49, riseDuration: 53, swayDuration: 15, delay: 6, opacity: 0.4, tint: "sage" },
  { size: 118, left: 57, riseDuration: 80, swayDuration: 23, delay: 33, opacity: 0.3, tint: "white" },
  { size: 52, left: 64, riseDuration: 43, swayDuration: 12, delay: 20, opacity: 0.46, tint: "burgundy" },
  { size: 146, left: 71, riseDuration: 84, swayDuration: 26, delay: 61, opacity: 0.26, tint: "white" },
  { size: 88, left: 79, riseDuration: 60, swayDuration: 17, delay: 12, opacity: 0.38, tint: "sage" },
  { size: 110, left: 87, riseDuration: 76, swayDuration: 22, delay: 45, opacity: 0.3, tint: "white" },
  { size: 60, left: 93, riseDuration: 50, swayDuration: 14, delay: 24, opacity: 0.42, tint: "white" },
  { size: 172, left: 36, riseDuration: 104, swayDuration: 30, delay: 70, opacity: 0.22, tint: "sage" },
  { size: 70, left: 18, riseDuration: 55, swayDuration: 15, delay: 37, opacity: 0.4, tint: "white" },
];

/**
 * Faint, slowly drifting background: a cloudy wash, a blueprint grid, a grain
 * overlay and slow bubbles. Purely decorative, behind all content, and fully
 * disabled under `prefers-reduced-motion`.
 */
export default function Backdrop() {
  return (
    <div aria-hidden="true">
      <div className="cloud-wash" />
      <div className="cloud-grid" />

      <svg className="cloud-grain" width="100%" height="100%" preserveAspectRatio="none">
        <filter id="cloud-grain-filter">
          <feTurbulence type="fractalNoise" baseFrequency="0.9" numOctaves="3" stitchTiles="stitch" />
          <feColorMatrix type="saturate" values="0" />
        </filter>
        <rect width="100%" height="100%" filter="url(#cloud-grain-filter)" />
      </svg>

      <div className="bubble-field">
        {BUBBLES.map((bubble, index) => (
          <div
            key={index}
            className="bubble-rise"
            style={{
              left: `${bubble.left}%`,
              animationDuration: `${bubble.riseDuration}s`,
              animationDelay: `-${bubble.delay}s`,
            }}
          >
            <div
              className="bubble-sway"
              style={{
                animationDuration: `${bubble.swayDuration}s`,
                animationDelay: `-${Math.round(bubble.delay / 3)}s`,
              }}
            >
              <span
                className="bubble"
                style={{
                  width: bubble.size,
                  height: bubble.size,
                  opacity: bubble.opacity,
                  backgroundImage: TINTS[bubble.tint],
                }}
              />
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
