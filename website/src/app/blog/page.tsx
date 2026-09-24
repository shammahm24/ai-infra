import type { Metadata } from "next";
import Link from "next/link";
import Section from "@/components/Section";
import { formatPostDate, getAllPosts } from "@/lib/posts";

export const metadata: Metadata = {
  title: "Blog",
  description:
    "Notes on architecture drift, dependency mapping, and keeping architecture accurate from design through deployment and operations.",
};

export default function BlogIndexPage() {
  const posts = getAllPosts();

  return (
    <Section
      eyebrow="Blog"
      title="Writing on Architecture Accuracy"
      description="Longer-form notes on why architecture falls out of date, what a maintained model makes possible, and how we think about the problem ArchitectureOS solves."
      headingLevel="h1"
    >
      {posts.length === 0 ? (
        <p className="text-[0.875rem] text-ink-soft">No posts published yet.</p>
      ) : (
        <div className="grid gap-4 md:grid-cols-2">
          {posts.map((post) => (
            <Link
              key={post.slug}
              href={`/blog/${post.slug}`}
              className="card group flex flex-col p-6"
            >
              <span className="text-[0.6875rem] text-ink-mute">
                <time dateTime={post.date}>{formatPostDate(post.date)}</time> ·{" "}
                {post.readingMinutes} min read
              </span>

              <h2 className="mt-3 text-balance text-[1.0625rem] text-ink transition-colors group-hover:text-burgundy">
                {post.title}
              </h2>

              <p className="mt-3 flex-1 text-[0.8125rem] text-ink-soft">{post.description}</p>

              <span className="mt-5 flex flex-wrap gap-1.5">
                {post.tags.map((tag) => (
                  <span key={tag} className="chip">
                    {tag}
                  </span>
                ))}
              </span>
            </Link>
          ))}
        </div>
      )}
    </Section>
  );
}
