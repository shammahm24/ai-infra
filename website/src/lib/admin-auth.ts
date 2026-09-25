export type AdminCredentials = {
  username: string;
  password: string;
};

/**
 * Reads the temporary signup viewer credentials from the environment.
 * Returns null when either half is missing, so callers can fail closed.
 *
 * Deliberately read at call time rather than at module load: this runs in
 * middleware, where Next may inline `process.env` references at build time.
 */
export function readAdminCredentials(): AdminCredentials | null {
  const username = process.env.ADMIN_USERNAME;
  const password = process.env.ADMIN_PASSWORD;

  if (!username || !password) return null;

  return { username, password };
}

async function sha256(value: string): Promise<Uint8Array> {
  const bytes = new TextEncoder().encode(value);
  return new Uint8Array(await crypto.subtle.digest("SHA-256", bytes));
}

/** Fixed-length, branch-free comparison so timing does not leak a prefix match. */
function equalDigests(a: Uint8Array, b: Uint8Array): boolean {
  if (a.length !== b.length) return false;
  let difference = 0;
  for (let index = 0; index < a.length; index += 1) {
    difference |= a[index] ^ b[index];
  }
  return difference === 0;
}

/**
 * Verifies an HTTP Basic `Authorization` header against the expected
 * credentials. Both the username and password are hashed before comparison, so
 * the comparison is over fixed-length values and does not leak credential
 * length. Both comparisons always run, so a wrong username and a wrong password
 * take the same amount of work.
 *
 * Basic auth sends credentials on every request, so this is only acceptable
 * behind HTTPS.
 */
export async function verifyBasicAuth(
  header: string | null,
  expected: AdminCredentials,
): Promise<boolean> {
  if (!header) return false;

  const [scheme, encoded] = header.split(" ");
  if (!scheme || scheme.toLowerCase() !== "basic" || !encoded) return false;

  let decoded: string;
  try {
    decoded = new TextDecoder().decode(Uint8Array.from(atob(encoded), (c) => c.charCodeAt(0)));
  } catch {
    return false;
  }

  // RFC 7617: the first colon separates the username from the password, so a
  // password may itself contain colons.
  const separator = decoded.indexOf(":");
  if (separator === -1) return false;

  const username = decoded.slice(0, separator);
  const password = decoded.slice(separator + 1);

  const [expectedUser, expectedPass, providedUser, providedPass] = await Promise.all([
    sha256(expected.username),
    sha256(expected.password),
    sha256(username),
    sha256(password),
  ]);

  const userMatches = equalDigests(expectedUser, providedUser);
  const passwordMatches = equalDigests(expectedPass, providedPass);

  return userMatches && passwordMatches;
}
