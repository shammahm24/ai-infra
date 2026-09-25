/**
 * Live diagnosis for the Mailgun configuration.
 *
 *   npm run check:mailgun                 # inspect config, then verify the key
 *   npm run check:mailgun -- you@x.com    # also send a real test message
 *
 * The API key is never printed. Loads .env.local / .env if present, otherwise
 * reads whatever is already in the environment.
 */
import { describeMailgunConfig, mailgunApiBase, sendEmail } from "../src/lib/mailgun";

// Optional chaining keeps this working on Node builds without loadEnvFile.
for (const file of [".env.local", ".env"]) {
  try {
    (process as unknown as { loadEnvFile?: (path: string) => void }).loadEnvFile?.(file);
  } catch {
    // The file may simply not exist; the environment may already be populated.
  }
}

function line(label: string, value: string): void {
  console.log(`  ${label.padEnd(16)} ${value}`);
}

/**
 * The credential probe below deliberately calls the REST API directly rather
 * than through the SDK: the point is to see the raw status and body, which is
 * what distinguishes a Mailgun rejection (JSON) from an outbound proxy
 * answering on its behalf (plain text such as "Forbidden").
 */
async function probeCredentials(): Promise<void> {
  const apiKey = process.env.MAILGUN_API_KEY;
  if (!apiKey) return;

  const base = mailgunApiBase();
  console.log(`\nVerifying credentials against ${base} ...`);

  try {
    const response = await fetch(`${base}/v3/domains?limit=5`, {
      headers: {
        Authorization: `Basic ${Buffer.from(`api:${apiKey}`).toString("base64")}`,
      },
      cache: "no-store",
    });

    const body = (await response.text()).replace(/\s+/g, " ").trim().slice(0, 300);
    line("status", String(response.status));
    line("body", body || "(empty)");

    if (response.ok) {
      console.log("  -> the key is valid for this region.");
      return;
    }

    console.log(
      "  -> rejected. If this body is plain text such as 'Forbidden' rather than JSON,\n" +
        "     something other than Mailgun answered (an outbound proxy). Otherwise try the\n" +
        "     other region: https://api.mailgun.net (US) or https://api.eu.mailgun.net (EU).",
    );
  } catch (error) {
    console.log(
      `  request failed before reaching Mailgun: ${error instanceof Error ? error.message : String(error)}`,
    );
    console.log("  -> check outbound network access from this machine, including proxy settings.");
  }
}

async function main(): Promise<void> {
  const report = describeMailgunConfig();

  console.log("\nMailgun configuration");
  line("configured", report.configured ? "yes" : "no");
  line("API base", report.apiBase);
  line("domain", report.domain ?? "(unset)");
  line("from", report.from ?? "(unset)");
  line("key id", report.keyId ?? "(unset)");
  line("key length", report.keyLength === null ? "(unset)" : String(report.keyLength));
  line("key fingerprint", report.keyFingerprint ?? "(unset)");
  line("reply-to", process.env.MAILGUN_REPLY_TO || "(unset)");
  line("notification to", process.env.LEAD_NOTIFICATION_EMAIL || "(unset)");

  console.log(
    "\n  Compare 'key id' with the key shown in the Mailgun dashboard. If it does not\n" +
      "  match the key you just created, the running process is still holding the old\n" +
      "  one: restart it (or redeploy) so the new value is loaded.",
  );

  if (report.issues.length > 0) {
    console.log("\nProblems found");
    for (const issue of report.issues) console.log(`  - ${issue}`);
    console.log("\nFix these before anything else; they explain most rejections.");
  } else {
    console.log("\nNo obvious configuration problems.");
  }

  if (!report.configured) {
    console.log("\nSet MAILGUN_API_KEY, MAILGUN_DOMAIN and MAILGUN_FROM_EMAIL first.");
    process.exit(1);
  }

  await probeCredentials();

  const target = process.argv[2];
  if (target) {
    console.log(`\nSending a test message to ${target} via the Mailgun SDK ...`);
    try {
      await sendEmail({
        to: target,
        subject: "Mailgun configuration test",
        text: "This is a test message from the bredwood website configuration check.\n\nIf you are reading this, outbound sending works.",
      });
      console.log("  -> accepted by Mailgun. Check the inbox, including spam.");
    } catch (error) {
      console.log(`  -> ${error instanceof Error ? error.message : String(error)}`);
      process.exit(1);
    }
  } else {
    console.log("\nTo also send a real test message:");
    console.log("  npm run check:mailgun -- you@example.com");
  }
}

void main();
