"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import Logo from "./Logo";
import { nav } from "@/lib/site";

export default function Nav() {
  const [open, setOpen] = useState(false);
  const pathname = usePathname();

  // Close the mobile panel whenever the route changes.
  useEffect(() => {
    setOpen(false);
  }, [pathname]);

  return (
    <header className="sticky top-0 z-40 border-b border-ink/8 bg-mist/80 backdrop-blur-md">
      <div className="shell flex h-16 items-center justify-between gap-6">
        <Link href="/" aria-label="Home" className="shrink-0">
          <Logo />
        </Link>

        <nav aria-label="Main" className="hidden items-center gap-7 lg:flex">
          {nav.map((item) => {
            const isBlog = item.href === "/blog";
            return (
              <Link
                key={item.href}
                href={item.href}
                className={`text-[0.8125rem] transition-colors hover:text-burgundy ${
                  isBlog && pathname.startsWith("/blog") ? "text-burgundy" : "text-ink-soft"
                }`}
              >
                {item.label}
              </Link>
            );
          })}
        </nav>

        <div className="hidden lg:block">
          <Link href="/?interest=early-access#contact" className="btn btn-primary">
            Apply for Early Access
          </Link>
        </div>

        <button
          type="button"
          onClick={() => setOpen((value) => !value)}
          aria-expanded={open}
          aria-controls="mobile-nav"
          aria-label={open ? "Close navigation" : "Open navigation"}
          className="-mr-2 grid size-10 shrink-0 place-items-center rounded-md text-ink transition-colors hover:text-burgundy lg:hidden"
        >
          <svg width="20" height="20" viewBox="0 0 20 20" fill="none" aria-hidden="true">
            {open ? (
              <path d="M5 5 L15 15 M15 5 L5 15" stroke="currentColor" strokeWidth="1.5" />
            ) : (
              <path d="M3 6 H17 M3 10 H17 M3 14 H17" stroke="currentColor" strokeWidth="1.5" />
            )}
          </svg>
        </button>
      </div>

      {open && (
        <div id="mobile-nav" className="border-t border-ink/8 bg-mist/95 backdrop-blur-md lg:hidden">
          <nav aria-label="Mobile" className="shell flex flex-col py-4">
            {nav.map((item) => (
              <Link
                key={item.href}
                href={item.href}
                className="py-2.5 text-[0.875rem] text-ink-soft transition-colors hover:text-burgundy"
              >
                {item.label}
              </Link>
            ))}
            <Link
              href="/?interest=early-access#contact"
              className="btn btn-primary mt-4 w-full"
            >
              Apply for Early Access
            </Link>
          </nav>
        </div>
      )}
    </header>
  );
}
