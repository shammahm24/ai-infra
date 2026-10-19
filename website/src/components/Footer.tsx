import Link from "next/link";
import Logo from "./Logo";
import { nav, site } from "@/lib/site";

export default function Footer() {
  return (
    <footer className="relative z-10 mt-20 border-t border-ink/8 bg-white/45">
      <div className="shell py-14">
        <div className="flex flex-col gap-12 lg:flex-row lg:justify-between">
          <div className="max-w-sm">
            <Logo />
            <p className="mt-4 text-[0.8125rem] text-ink-soft">{site.tagline}</p>
            <p className="mt-5 text-[0.8125rem] text-ink-mute">
              <a href={`mailto:${site.contactEmail}`} className="transition-colors hover:text-burgundy">
                {site.contactEmail}
              </a>
            </p>
          </div>

          <nav aria-label="Footer" className="grid grid-cols-2 gap-x-10 gap-y-3 sm:grid-cols-3">
            {nav.map((item) => (
              <Link
                key={item.href}
                href={item.href}
                className="text-[0.8125rem] text-ink-soft transition-colors hover:text-burgundy"
              >
                {item.label}
              </Link>
            ))}
          </nav>
        </div>

        <div className="mt-12 flex flex-col gap-3 border-t border-ink/8 pt-6 text-[0.75rem] text-ink-mute sm:flex-row sm:items-center sm:justify-between">
          <p>
            &copy; {new Date().getFullYear()} {site.brand}. All rights reserved.
          </p>
          <p>
            {site.product} is in active development with a small group of early-access teams.
          </p>
        </div>
      </div>
    </footer>
  );
}
