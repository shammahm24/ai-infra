import { NextResponse, type NextRequest } from "next/server";
import { readAdminCredentials, verifyBasicAuth } from "@/lib/admin-auth";

/**
 * HTTP Basic auth in front of the signup viewer.
 *
 * This is a deliberately temporary measure for an internal interest list: it
 * adds no session, no login page and no database tables. Basic auth sends the
 * credentials on every request, so the route must only ever be reached over
 * HTTPS (Coolify terminates TLS in front of the container).
 *
 * The matcher below is the only thing protecting the data. If a route that
 * exposes lead data is ever added elsewhere, extend the matcher.
 */

const REALM = "bredwood signups";

function unauthorised(): NextResponse {
  return new NextResponse("Authentication required.", {
    status: 401,
    headers: {
      "WWW-Authenticate": `Basic realm="${REALM}"`,
      "Cache-Control": "no-store",
    },
  });
}

export async function middleware(request: NextRequest) {
  const credentials = readAdminCredentials();

  // Fail closed, and without a challenge header so the browser does not prompt
  // for credentials that could never succeed.
  if (!credentials) {
    return new NextResponse(
      "Signup viewer is not configured. Set ADMIN_USERNAME and ADMIN_PASSWORD.",
      { status: 503, headers: { "Cache-Control": "no-store" } },
    );
  }

  const authorised = await verifyBasicAuth(request.headers.get("authorization"), credentials);
  if (!authorised) return unauthorised();

  const response = NextResponse.next();
  response.headers.set("Cache-Control", "no-store");
  return response;
}

export const config = {
  matcher: ["/leads", "/leads/:path*"],
};
