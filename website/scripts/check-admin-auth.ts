/**
 * Checks for the temporary Basic auth guard on /leads.
 *
 * Run with `npm test`.
 */
import { readAdminCredentials, verifyBasicAuth } from "../src/lib/admin-auth";

let failures = 0;

function check(label: string, condition: boolean, detail?: string): void {
  if (condition) {
    console.log(`  ok    ${label}`);
    return;
  }
  failures += 1;
  console.error(`  FAIL  ${label}${detail ? ` — ${detail}` : ""}`);
}

function header(username: string, password: string): string {
  return `Basic ${Buffer.from(`${username}:${password}`, "utf8").toString("base64")}`;
}

const CREDENTIALS = { username: "analyst", password: "correct horse battery staple" };

async function run(): Promise<void> {
  console.log("\nverifyBasicAuth");

  check("accepts the right credentials", await verifyBasicAuth(header("analyst", "correct horse battery staple"), CREDENTIALS));
  check("rejects a wrong password", !(await verifyBasicAuth(header("analyst", "wrong"), CREDENTIALS)));
  check("rejects a wrong username", !(await verifyBasicAuth(header("someone", "correct horse battery staple"), CREDENTIALS)));
  check("rejects a missing header", !(await verifyBasicAuth(null, CREDENTIALS)));
  check("rejects an empty header", !(await verifyBasicAuth("", CREDENTIALS)));
  check("rejects a bare token with no scheme", !(await verifyBasicAuth("Basic", CREDENTIALS)));
  check("rejects a non-basic scheme", !(await verifyBasicAuth(`Bearer ${Buffer.from("analyst:x").toString("base64")}`, CREDENTIALS)));
  check("rejects undecodable base64", !(await verifyBasicAuth("Basic !!!!not-base64!!!!", CREDENTIALS)));
  check("rejects a payload with no colon", !(await verifyBasicAuth(`Basic ${Buffer.from("analyst").toString("base64")}`, CREDENTIALS)));

  check("accepts a lowercase scheme", await verifyBasicAuth(header("analyst", "correct horse battery staple").replace("Basic", "basic"), CREDENTIALS));
  check("rejects a truncated password", !(await verifyBasicAuth(header("analyst", "correct horse battery stapl"), CREDENTIALS)));
  check("rejects a password with trailing whitespace", !(await verifyBasicAuth(header("analyst", " correct horse battery staple"), CREDENTIALS)));

  const colonPassword = { username: "analyst", password: "a:b:c" };
  check("allows colons inside the password", await verifyBasicAuth(header("analyst", "a:b:c"), colonPassword));
  check("does not truncate at the first colon", !(await verifyBasicAuth(header("analyst", "a"), colonPassword)));

  const empty = { username: "", password: "" };
  check("an empty header does not match empty credentials", !(await verifyBasicAuth(null, empty)));

  console.log("\nreadAdminCredentials");

  delete process.env.ADMIN_USERNAME;
  delete process.env.ADMIN_PASSWORD;
  check("returns null when nothing is set", readAdminCredentials() === null);

  process.env.ADMIN_USERNAME = "analyst";
  check("returns null when only the username is set", readAdminCredentials() === null);

  process.env.ADMIN_PASSWORD = "secret";
  const configured = readAdminCredentials();
  check("returns both values when both are set", configured?.username === "analyst" && configured?.password === "secret");

  process.env.ADMIN_USERNAME = "";
  check("treats an empty username as unset", readAdminCredentials() === null);

  delete process.env.ADMIN_USERNAME;
  delete process.env.ADMIN_PASSWORD;

  console.log(
    failures === 0 ? "\nAll admin auth checks passed." : `\n${failures} admin auth check(s) failed.`,
  );
  process.exit(failures === 0 ? 0 : 1);
}

void run();
