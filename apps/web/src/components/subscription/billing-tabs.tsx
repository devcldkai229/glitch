"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";

const TABS = [
  { key: "plan", path: "" },
  { key: "usage", path: "/usage" },
  { key: "invoices", path: "/invoices" },
  { key: "activity", path: "/activity" },
] as const;

/** Plan / Usage / Invoices / Activity switcher shared by personal and community billing. */
export function BillingTabs({ base }: { base: string }) {
  const t = useT();
  const pathname = usePathname();
  return (
    <nav aria-label={t("billing.title")} className="mb-6 flex gap-1 overflow-x-auto border-b border-glitch-border/70">
      {TABS.map((tab) => {
        const href = `${base}${tab.path}`;
        const active = tab.path === "" ? pathname === base : pathname.startsWith(href);
        return (
          <Link
            key={tab.key}
            href={href}
            aria-current={active ? "page" : undefined}
            className={cn(
              "-mb-px border-b-2 px-3 py-2 text-sm font-medium whitespace-nowrap transition-colors focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none",
              active ? "border-glitch-accent text-glitch-text" : "border-transparent text-glitch-muted hover:text-glitch-text",
            )}
          >
            {t(`billingPages.tabs.${tab.key}`)}
          </Link>
        );
      })}
    </nav>
  );
}
