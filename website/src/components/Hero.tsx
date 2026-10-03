import Link from "next/link";
import PipelineDiagram from "./PipelineDiagram";
import { site } from "@/lib/site";

export default function Hero() {
  return (
    <section className="relative z-10 pt-14 pb-6 sm:pt-20 sm:pb-10">
      <div className="shell grid items-center gap-12 lg:grid-cols-12 lg:gap-14">
        <div className="min-w-0 lg:col-span-7">
          <p className="eyebrow text-burgundy">{site.category}</p>

          <h1 className="mt-4 text-balance text-[2.05rem] leading-[1.08] text-ink sm:text-[2.7rem] lg:text-[3rem]">
            Design, build, and run your infrastructure from one platform
          </h1>

          <p className="mt-4 text-[1.0625rem] font-semibold text-ink">{site.tagline}</p>

          <p className="mt-5 max-w-2xl text-[0.9375rem] text-ink-soft sm:text-base">
            {site.heroSubheadline}
          </p>

          <div className="mt-8 flex flex-wrap gap-3">
            <Link href="/?interest=early-access#contact" className="btn btn-primary">
              Request Early Access
            </Link>
            <Link href="/?interest=design-partner#contact" className="btn btn-ghost">
              Become a Design Partner
            </Link>
          </div>

          <p className="mt-7 text-[0.8125rem] text-ink-mute">
            In development with a small group of design partners.
          </p>
        </div>

        <div className="min-w-0 lg:col-span-5">
          <PipelineDiagram />
        </div>
      </div>
    </section>
  );
}
