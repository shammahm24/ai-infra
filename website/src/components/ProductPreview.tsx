/**
 * Interface screens straight after the hero. No heading, no caption.
 *
 * Cropped by hand from a single generated image, so they are displayed at a size
 * where the interface reads as texture rather than as legible screens —
 * enlarging them exposes the softness of the source.
 */
const SCREENS = [
  { src: "/screenshots/screenshot1.png", width: 759, height: 502 },
  { src: "/screenshots/screenshot2.png", width: 746, height: 500 },
  { src: "/screenshots/screenshot3.png", width: 922, height: 495 },
];

export default function ProductPreview() {
  return (
    <section aria-label="Interface" className="relative z-10 pb-8 pt-2 sm:pb-12">
      {/* Wider than the standard shell so the screens read a little larger. */}
      <div className="mx-auto w-full max-w-[84rem] px-6">
        <div className="-mx-6 flex snap-x snap-mandatory gap-3 overflow-x-auto px-6 pb-2 md:mx-0 md:grid md:grid-cols-3 md:gap-4 md:overflow-visible md:px-0 md:pb-0">
          {SCREENS.map((screen, index) => (
            <figure
              key={screen.src}
              className="min-w-[78%] snap-center overflow-hidden rounded-lg border border-ink/10 bg-white shadow-[0_1px_2px_rgba(10,10,11,0.04)] md:min-w-0"
            >
              {/*
                A plain img is deliberate: these are static PNGs, and next/image
                would need sharp in the standalone container for no benefit here.
              */}
              <img
                src={screen.src}
                alt={`ArchitectureOS interface screen ${index + 1}`}
                width={screen.width}
                height={screen.height}
                loading="lazy"
                decoding="async"
                className="aspect-[3/2] w-full object-cover object-top"
              />
            </figure>
          ))}
        </div>
      </div>
    </section>
  );
}
