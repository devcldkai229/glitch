"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { Menu, X } from "lucide-react";

import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

const navLinks = [
  { href: "#product", label: "landing.nav.product" },
  { href: "#discover", label: "landing.nav.discover" },
  { href: "#community", label: "landing.nav.community" },
  { href: "#next", label: "landing.nav.next" },
];

export function MarketingNavbar() {
  const t = useT();
  const [scrolled, setScrolled] = useState(false);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 24);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  return (
    <header
      className={cn(
        "fixed inset-x-0 top-0 z-50 transition-[background-color,border-color,backdrop-filter] duration-300",
        scrolled || open
          ? "border-b border-glitch-border/80 bg-glitch-bg/85 backdrop-blur-md"
          : "border-b border-transparent bg-transparent",
      )}
    >
      <div className="mx-auto flex h-14 max-w-6xl items-center justify-between px-4 sm:px-6 lg:px-8">
        <Link
          href="/#hero"
          className="font-display text-lg font-semibold tracking-tight text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
        >
          GLITCH
        </Link>

        <nav className="hidden items-center gap-8 md:flex" aria-label={t("landing.nav.primary")}>
          {navLinks.map((link) => (
            <a
              key={link.href}
              href={link.href}
              className="text-sm text-glitch-muted transition-colors hover:text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
            >
              {t(link.label)}
            </a>
          ))}
        </nav>

        <div className="hidden items-center gap-2 md:flex">
          <Link
            href="/login"
            className={cn(buttonVariants({ variant: "ghost" }))}
          >
            {t("landing.nav.signIn")}
          </Link>
          <Link href="/register" className={cn(buttonVariants())}>
            {t("landing.nav.getStarted")}
          </Link>
        </div>

        <button
          type="button"
          className="inline-flex size-9 items-center justify-center rounded-lg text-glitch-text md:hidden focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
          aria-expanded={open}
          aria-controls="mobile-nav"
          aria-label={open ? t("landing.nav.closeMenu") : t("landing.nav.openMenu")}
          onClick={() => setOpen((v) => !v)}
        >
          {open ? <X className="size-5" /> : <Menu className="size-5" />}
        </button>
      </div>

      {open ? (
        <div
          id="mobile-nav"
          className="border-t border-glitch-border bg-glitch-bg/95 px-4 py-4 md:hidden"
        >
          <nav className="flex flex-col gap-3" aria-label={t("landing.nav.mobile")}>
            {navLinks.map((link) => (
              <a
                key={link.href}
                href={link.href}
                className="rounded-lg px-2 py-2 text-sm text-glitch-muted hover:bg-glitch-surface hover:text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
                onClick={() => setOpen(false)}
              >
                {t(link.label)}
              </a>
            ))}
            <div className="mt-2 flex flex-col gap-2 border-t border-glitch-border pt-3">
              <Link
                href="/login"
                className={cn(buttonVariants({ variant: "outline" }), "w-full")}
                onClick={() => setOpen(false)}
              >
                {t("landing.nav.signIn")}
              </Link>
              <Link
                href="/register"
                className={cn(buttonVariants(), "w-full")}
                onClick={() => setOpen(false)}
              >
                {t("landing.nav.getStarted")}
              </Link>
            </div>
          </nav>
        </div>
      ) : null}
    </header>
  );
}
