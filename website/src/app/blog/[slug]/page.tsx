import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { formatPostDate, getPost, getPostSlugs } from "@/lib/posts";
import { site } from "@/lib/site";

export const dynamicParams = false;

export function generateStaticParams() {
  return getPostSlugs().map((slug) => ({ slug }));
}

type PageProps = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { slug } = await params;
  const post = getPost(slug);
  if (!post) return { title: "Post not found" };

  return {
    title: post.title,
    description: post.description,
    alternates: { canonical: `/blog/${post.slug}` },
    openGraph: {
      type: "article",
      title: post.title,
      description: post.description,
      url: `${site.url}/blog/${post.slug}`,
      publishedTime: post.date,
    },
  };
}

export default async function BlogPostPage({ params }: PageProps) {
  const { slug } = await params;
  const post = getPost(slug);
  if (!post) notFound();

  return (
    <article className="relative z-10 py-14 sm:py-20">
      <div className="shell max-w-3xl">
        <Link
          href="/blog"
          className="text-[0.75rem] text-ink-mute transition-colors hover:text-burgundy"
        >
          &larr; All posts
        </Link>

        <header className="mt-6">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[0.6875rem] text-ink-mute">
            <time dateTime={post.date}>{formatPostDate(post.date)}</time>
            <span aria-hidden="true">·</span>
            <span>{post.readingMinutes} min read</span>
            <span aria-hidden="true">·</span>
            <span>{post.author}</span>
          </div>

          <h1 className="mt-4 text-balance text-[1.6rem] text-ink sm:text-[2.1rem]">
            {post.title}
          </h1>

          <p className="mt-5 text-[0.9375rem] text-ink-soft">{post.description}</p>
        </header>

        {/* Authored in-repo markdown, so this HTML is trusted. */}
        <div className="prose-blog mt-10" dangerouslySetInnerHTML={{ __html: post.html }} />

        <div className="mt-10 flex flex-wrap gap-1.5">
          {post.tags.map((tag) => (
            <span key={tag} className="chip">
              {tag}
            </span>
          ))}
        </div>

        <aside className="card mt-12 p-6">
          <h2 className="text-[0.9375rem] text-ink">
            {site.product} is in early access
          </h2>
          <p className="mt-2 text-[0.8125rem] text-ink-soft">
            We are working with a small number of engineering teams to keep architecture,
            infrastructure, and production reality synchronized.
          </p>
          <Link href="/?interest=early-access#contact" className="btn btn-primary mt-5">
            Request Early Access
          </Link>
        </aside>
      </div>
    </article>
  );
}
