import Link from "next/link";
import { getT } from "@/i18n/server";

const year = new Date().getFullYear();

export async function MarketingFooter() {
  const t = await getT();
  return (
    <footer className="border-t border-glitch-border bg-glitch-bg">
      <div className="mx-auto flex max-w-6xl flex-col gap-8 px-4 py-12 sm:px-6 lg:flex-row lg:items-start lg:justify-between lg:px-8">
        <div className="max-w-sm">
          <p className="font-display text-lg font-semibold text-glitch-text">
            GLITCH
          </p>
          <p className="mt-2 text-sm leading-relaxed text-glitch-muted">
            {t("landing.footer.tagline")}
          </p>
        </div>

        <div className="flex flex-wrap gap-x-10 gap-y-6 text-sm">
          <div className="flex flex-col gap-2">
            <span className="text-xs tracking-wide text-glitch-muted uppercase">
              {t("landing.footer.explore")}
            </span>
            <a href="#product" className="text-glitch-text hover:text-glitch-accent">
              {t("landing.nav.product")}
            </a>
            <a href="#discover" className="text-glitch-text hover:text-glitch-accent">
              {t("landing.nav.discover")}
            </a>
            <a href="#community" className="text-glitch-text hover:text-glitch-accent">
              {t("landing.nav.community")}
            </a>
            <a href="#next" className="text-glitch-text hover:text-glitch-accent">
              {t("landing.nav.next")}
            </a>
          </div>
          <div className="flex flex-col gap-2">
            <span className="text-xs tracking-wide text-glitch-muted uppercase">
              {t("landing.footer.account")}
            </span>
            <Link href="/login" className="text-glitch-text hover:text-glitch-accent">
              {t("landing.nav.signIn")}
            </Link>
            <Link
              href="/register"
              className="text-glitch-text hover:text-glitch-accent"
            >
              {t("landing.nav.getStarted")}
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
