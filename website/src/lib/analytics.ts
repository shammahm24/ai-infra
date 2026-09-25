import posthog from "posthog-js";

export const analyticsEnabled = Boolean(process.env.NEXT_PUBLIC_POSTHOG_KEY);
export const posthogHost = process.env.NEXT_PUBLIC_POSTHOG_HOST ?? "https://us.i.posthog.com";
export const posthogKey = process.env.NEXT_PUBLIC_POSTHOG_KEY;

/** Analytics must never be able to break the page, so every call is guarded. */
export function capture(event: string, properties?: Record<string, unknown>): void {
  if (!analyticsEnabled) return;
  try {
    posthog.capture(event, properties);
  } catch {
    /* ignore */
  }
}
