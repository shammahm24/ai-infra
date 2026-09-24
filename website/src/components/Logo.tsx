import { site } from "@/lib/site";

function GraphMark() {
  return (
    <svg
      width="22"
      height="22"
      viewBox="0 0 22 22"
      fill="none"
      aria-hidden="true"
      className="shrink-0 text-burgundy"
    >
      <path
        d="M4.8 5.9 L15.4 4.2 M4.8 5.9 L10.4 16.6 M10.4 16.6 L15.4 4.2"
        stroke="currentColor"
        strokeOpacity="0.42"
        strokeWidth="1.1"
      />
      <circle cx="4.8" cy="5.9" r="2.5" fill="currentColor" />
      <circle cx="10.4" cy="16.6" r="2.1" fill="currentColor" fillOpacity="0.75" />
      <circle cx="15.4" cy="4.2" r="2.5" className="text-sage" fill="currentColor" />
    </svg>
  );
}

export default function Logo({ className = "" }: { className?: string }) {
  return (
    <span className={`inline-flex items-center gap-2 ${className}`}>
      <GraphMark />
      <span className="text-[1.0625rem] font-bold tracking-tight text-ink">
        {site.brand}
        <span className="font-normal text-ink-mute">{site.brandSuffix}</span>
      </span>
    </span>
  );
}
