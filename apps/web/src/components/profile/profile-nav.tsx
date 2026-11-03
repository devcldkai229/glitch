"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useSyncExternalStore } from "react";

import { cn } from "@/lib/utils";

const PRIMARY = [
  { href: "/app/profile", label: "Overview", exact: true },
  { href: "/app/profile/edit", label: "Edit", exact: false },
  { href: "/app/profile/interests", label: "Interests", exact: false },
  {
    href: "/app/profile/settings/privacy",
    label: "Settings",
    exact: false,
    matchPrefix: "/app/profile/settings",
  },
] as const;

function isActive(
  pathname: string,
  item: (typeof PRIMARY)[number],
): boolean {
  if (item.exact) return pathname === item.href;
  if ("matchPrefix" in item && item.matchPrefix) {
    return pathname.startsWith(item.matchPrefix);
  }
  return pathname === item.href || pathname.startsWith(`${item.href}/`);
}

function useIsClient() {
  return useSyncExternalStore(
    () => () => {},
    () => true,
    () => false,
  );
}

export function ProfileNav() {
  const pathname = usePathname();
  const ready = useIsClient();

  return (
    <nav
      aria-label="Profile sections"
      className="flex gap-1 overflow-x-auto border-b border-glitch-border/80 pb-px"
    >
      {PRIMARY.map((item) => {
        const active = ready && isActive(pathname, item);
        return (
          <Link
            key={item.href}
            href={item.href}
            className={cn(
              "shrink-0 rounded-t-md px-3 py-2 text-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
              active
                ? "border-b-2 border-glitch-accent font-medium text-glitch-text"
                : "text-glitch-muted hover:text-glitch-text",
            )}
            aria-current={active ? "page" : undefined}
          >
            {item.label}
          </Link>
        );
      })}
    </nav>
  );
}

const SETTINGS = [
  { href: "/app/profile/settings/privacy", label: "Privacy" },
  { href: "/app/profile/settings/notifications", label: "Notifications" },
  { href: "/app/profile/settings/membership", label: "Membership" },
  { href: "/app/profile/settings/blocked", label: "Blocked" },
  { href: "/app/profile/settings/sessions", label: "Sessions" },
  { href: "/app/profile/settings/account", label: "Account" },
] as const;

export function SettingsSideNav() {
  const pathname = usePathname();
  const ready = useIsClient();

  return (
    <nav
      aria-label="Account settings"
      className="flex gap-1 overflow-x-auto lg:flex-col lg:gap-0.5 lg:overflow-visible"
    >
      {SETTINGS.map((item) => {
        const active = ready && pathname === item.href;
        return (
          <Link
            key={item.href}
            href={item.href}
            className={cn(
              "shrink-0 rounded-lg px-3 py-2 text-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
              active
                ? "bg-glitch-surface text-glitch-text"
                : "text-glitch-muted hover:bg-glitch-surface/60 hover:text-glitch-text",
            )}
            aria-current={active ? "page" : undefined}
          >
            {item.label}
          </Link>
        );
      })}
    </nav>
  );
}
