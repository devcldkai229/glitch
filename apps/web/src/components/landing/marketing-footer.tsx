import Link from "next/link";

const year = new Date().getFullYear();

export function MarketingFooter() {
  return (
    <footer className="border-t border-glitch-border bg-glitch-bg">
      <div className="mx-auto flex max-w-6xl flex-col gap-8 px-4 py-12 sm:px-6 lg:flex-row lg:items-start lg:justify-between lg:px-8">
        <div className="max-w-sm">
          <p className="font-display text-lg font-semibold text-glitch-text">
            GLITCH
          </p>
          <p className="mt-2 text-sm leading-relaxed text-glitch-muted">
            An AI-native, real-time community platform for people who want room
            to gather and grow.
          </p>
        </div>

        <div className="flex flex-wrap gap-x-10 gap-y-6 text-sm">
          <div className="flex flex-col gap-2">
            <span className="text-xs tracking-wide text-glitch-muted uppercase">
              Explore
            </span>
            <a href="#product" className="text-glitch-text hover:text-glitch-accent">
              Product
            </a>
            <a href="#discover" className="text-glitch-text hover:text-glitch-accent">
              Discover
            </a>
            <a href="#community" className="text-glitch-text hover:text-glitch-accent">
              Community
            </a>
            <a href="#next" className="text-glitch-text hover:text-glitch-accent">
              What&apos;s Next
            </a>
          </div>
          <div className="flex flex-col gap-2">
            <span className="text-xs tracking-wide text-glitch-muted uppercase">
              Account
            </span>
            <Link href="/login" className="text-glitch-text hover:text-glitch-accent">
              Sign In
            </Link>
            <Link
              href="/register"
              className="text-glitch-text hover:text-glitch-accent"
            >
              Get Started
            </Link>
          </div>
        </div>
      </div>
      <div className="border-t border-glitch-border/60">
        <p className="mx-auto max-w-6xl px-4 py-4 text-xs text-glitch-muted sm:px-6 lg:px-8">
          © {year} GLITCH. All rights reserved.
        </p>
      </div>
    </footer>
  );
}
