import Link from "next/link";

export default function NotFound() {
  return (
    <div className="relative z-10 py-24 sm:py-32">
      <div className="shell max-w-2xl text-center">
        <p className="eyebrow text-burgundy">404</p>
        <h1 className="mt-4 text-balance text-[1.6rem] text-ink sm:text-[2rem]">
          That page is not in the graph
        </h1>
        <p className="mt-4 text-[0.9375rem] text-ink-soft">
          The page you asked for does not exist, or it moved. Nothing is broken on your side.
        </p>
        <div className="mt-8 flex flex-wrap justify-center gap-3">
          <Link href="/" className="btn btn-primary">
            Back to the home page
          </Link>
          <Link href="/blog" className="btn btn-ghost">
            Read the blog
          </Link>
        </div>
      </div>
    </div>
  );
}
