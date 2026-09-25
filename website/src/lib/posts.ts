import fs from "node:fs";
import path from "node:path";
import { marked } from "marked";

const BLOG_DIR = path.join(process.cwd(), "content", "blog");
const WORDS_PER_MINUTE = 200;
const DEFAULT_AUTHOR = "bredwood";

export type Post = {
  slug: string;
  title: string;
  description: string;
  date: string;
  author: string;
  tags: string[];
  readingMinutes: number;
  html: string;
};

export type PostSummary = Omit<Post, "html">;

/**
 * Posts are authored in-repo markdown, so the rendered HTML is trusted and is
 * not sanitized. Do not feed user-supplied markdown through this module.
 */
function splitFrontmatter(raw: string): { fields: Record<string, string>; body: string } {
  const match = /^---\r?\n([\s\S]*?)\r?\n---\r?\n?/.exec(raw);
  if (!match) return { fields: {}, body: raw };

  const fields: Record<string, string> = {};
  for (const line of match[1].split(/\r?\n/)) {
    const separator = line.indexOf(":");
    if (separator === -1) continue;
    const key = line.slice(0, separator).trim();
    const value = line.slice(separator + 1).trim();
    if (key) fields[key] = value;
  }

  return { fields, body: raw.slice(match[0].length) };
}

function parseTags(value: string | undefined): string[] {
  if (!value) return [];
  return value
    .replace(/^\[|\]$/g, "")
    .split(",")
    .map((tag) => tag.trim().replace(/^["']|["']$/g, ""))
    .filter(Boolean);
}

function readingMinutes(body: string): number {
  const words = body.trim().split(/\s+/).filter(Boolean).length;
  return Math.max(1, Math.round(words / WORDS_PER_MINUTE));
}

let cache: Post[] | null = null;

function loadPosts(): Post[] {
  if (cache) return cache;
  if (!fs.existsSync(BLOG_DIR)) return (cache = []);

  const files = fs.readdirSync(BLOG_DIR).filter((file) => file.endsWith(".md"));

  cache = files
    .map((file) => {
      const slug = file.replace(/\.md$/, "");
      const { fields, body } = splitFrontmatter(fs.readFileSync(path.join(BLOG_DIR, file), "utf8"));

      return {
        slug,
        title: fields.title ?? slug,
        description: fields.description ?? "",
        date: fields.date ?? "1970-01-01",
        author: fields.author ?? DEFAULT_AUTHOR,
        tags: parseTags(fields.tags),
        readingMinutes: readingMinutes(body),
        html: marked.parse(body, { async: false }) as string,
      } satisfies Post;
    })
    .sort((a, b) => (a.date < b.date ? 1 : a.date > b.date ? -1 : 0));

  return cache;
}

export function getAllPosts(): PostSummary[] {
  return loadPosts().map(({ html: _html, ...summary }) => summary);
}

export function getPostSlugs(): string[] {
  return loadPosts().map((post) => post.slug);
}

export function getPost(slug: string): Post | undefined {
  return loadPosts().find((post) => post.slug === slug);
}

export function formatPostDate(date: string): string {
  const parsed = new Date(`${date}T00:00:00Z`);
  if (Number.isNaN(parsed.getTime())) return date;
  return parsed.toLocaleDateString("en-US", {
    year: "numeric",
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  });
}
