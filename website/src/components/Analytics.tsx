"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef } from "react";
import posthog from "posthog-js";
import { analyticsEnabled, posthogHost, posthogKey } from "@/lib/analytics";

/**
 * Initialises PostHog once and records a pageview per client-side navigation.
 * Renders nothing and stays inert when NEXT_PUBLIC_POSTHOG_KEY is unset.
 */
export default function Analytics() {
  const pathname = usePathname();
  const ready = useRef(false);

  useEffect(() => {
    if (!analyticsEnabled || ready.current) return;
    posthog.init(posthogKey as string, {
      api_host: posthogHost,
      defaults: "2025-05-24",
      capture_pageview: false,
      capture_pageleave: true,
      person_profiles: "identified_only",
    });
    ready.current = true;
  }, []);

  useEffect(() => {
    if (!analyticsEnabled || !ready.current) return;
    try {
      posthog.capture("$pageview");
    } catch {
      /* ignore */
    }
  }, [pathname]);

  return null;
}
