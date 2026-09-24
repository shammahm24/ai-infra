import Link from "next/link";
import Section from "./Section";
import { formatPostDate, getAllPosts } from "@/lib/posts";

export default function BlogHighlight() {
  const posts = getAllPosts().slice(0, 3);
  if (posts.length === 0) return null;

  return (
    <Section
      eyebrow="Blog"
      title="Why This Problem Exists"
      description="Notes on architecture drift, dependency mapping, and keeping design and production in the same conversation."
    >
      <div className="grid gap-4 md:grid-cols-3">
        {posts.map((post) => (
          <Link
            key={post.slug}
            href={`/blog/${post.slug}`}
            className="card group flex flex-col p-5"
          >
            <span className="text-[0.6875rem] text-ink-mute">
              {formatPostDate(post.date)} · {post.readingMinutes} min read
            </span>
            <h3 className="mt-3 text-balance text-[0.9375rem] text-ink transition-colors group-hover:text-burgundy">
              {post.title}
            </h3>
            <p className="mt-2 text-[0.8125rem] text-ink-soft">{post.description}</p>
            <span className="mt-4 text-[0.75rem] text-burgundy">Read the post &rarr;</span>
          </Link>
        ))}
      </div>

      <div className="mt-8">
        <Link href="/blog" className="btn btn-ghost">
          View all posts
        </Link>
      </div>
    </Section>
  );
}
