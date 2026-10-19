import Link from "next/link";
import { site } from "@/lib/site";

export default function Hero() {
  return (
    <section className="relative z-10 pb-8 pt-16 sm:pb-12 sm:pt-24">
      <div className="shell">
        <div className="max-w-3xl">
          <p className="eyebrow text-burgundy">{site.category}</p>

          <h1 className="mt-4 text-balance text-[2.15rem] leading-[1.08] text-ink sm:text-[2.9rem] lg:text-[3.35rem]">
            Go from application code to AWS infrastructure, faster.
          </h1>

          <p className="mt-5 text-[1.0625rem] text-ink-soft">{site.heroSubheadline}</p>

          <p className="mt-4 text-[0.9375rem] font-semibold text-ink">{site.tagline}</p>

          <div className="mt-8 flex flex-wrap gap-3">
            <Link href="/?interest=early-access#contact" className="btn btn-primary">
              Apply for Early Access
            </Link>
            <Link href="#how-it-works" className="btn btn-ghost">
              See How It Works
            </Link>
          </div>
        </div>
      </div>
    </section>
  );
}
