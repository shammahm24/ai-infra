import type { Metadata } from "next";
import { JetBrains_Mono } from "next/font/google";
import "./globals.css";
import Analytics from "@/components/Analytics";
import Backdrop from "@/components/Backdrop";
import Footer from "@/components/Footer";
import Nav from "@/components/Nav";
import { site } from "@/lib/site";

const jetbrainsMono = JetBrains_Mono({
  subsets: ["latin"],
  variable: "--font-jetbrains-mono",
  display: "swap",
});

const headline = `${site.product} — Design, build, and run your infrastructure from one platform`;

export const metadata: Metadata = {
  metadataBase: new URL(site.url),
  title: {
    default: headline,
    template: `%s · ${site.product}`,
  },
  description: site.description,
  applicationName: site.brand,
  keywords: [
    "agentic devops",
    "cloud infrastructure automation",
    "infrastructure as code",
    "multi-cloud",
    "terraform",
    "aws",
    "gcp",
    "architecture",
  ],
  authors: [{ name: site.brand }],
  openGraph: {
    type: "website",
    siteName: site.brand,
    url: site.url,
    title: headline,
    description: site.description,
  },
  twitter: {
    card: "summary_large_image",
    title: headline,
    description: site.description,
  },
  robots: { index: true, follow: true },
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={jetbrainsMono.variable}>
      <body>
        <a
          href="#main"
          className="sr-only rounded-md bg-ink px-4 py-2 text-[0.8125rem] text-white focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-50"
        >
          Skip to content
        </a>

        <Backdrop />
        <Nav />
        <main id="main" className="relative z-10">
          {children}
        </main>
        <Footer />
        <Analytics />
      </body>
    </html>
  );
}
