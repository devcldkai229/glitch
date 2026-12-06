"use client";

import { Menu, Search } from "lucide-react";

import { useShell } from "@/components/app-shell/shell-context";
import { ThemeToggle } from "@/components/common/theme-toggle";
import { Button } from "@/components/ui/button";
import { useUiStore } from "@/stores/ui-store";
import { useT } from "@/i18n/provider";

export function AppTopBar({ title }: { title?: string }) {
  const { openSearch } = useShell();
  const t = useT();
  const setSidebarOpen = useUiStore((s) => s.setSidebarOpen);

  return (
    <header className="sticky top-0 z-30 flex h-14 shrink-0 items-center gap-3 border-b border-glitch-border/80 bg-glitch-bg/90 px-3 backdrop-blur-md sm:px-5">
      <Button
        variant="ghost"
        size="icon"
        className="lg:hidden"
        aria-label={t("nav.openNavigation")}
        onClick={() => setSidebarOpen(true)}
      >
        <Menu className="size-5" />
      </Button>

      <div className="min-w-0 flex-1">
        <h1 className="truncate font-display text-base font-semibold tracking-tight text-glitch-text sm:text-lg">
          {title ? t(title) : t("nav.home")}
        </h1>
      </div>

      <Button
        variant="outline"
        className="hidden h-9 max-w-xs flex-1 justify-start gap-2 border-glitch-border bg-glitch-surface/60 text-glitch-muted sm:inline-flex md:max-w-sm"
        onClick={openSearch}
        aria-label={t("nav.openSearch")}
      >
        <Search className="size-4 shrink-0" aria-hidden />
        <span className="truncate text-sm">{t("nav.searchPlaceholder")}</span>
        <kbd className="ml-auto hidden rounded border border-glitch-border px-1.5 py-0.5 font-mono text-[10px] text-glitch-muted lg:inline">
          ⌘K
        </kbd>
      </Button>

      <Button
        variant="ghost"
        size="icon"
        className="sm:hidden"
        aria-label={t("nav.openSearch")}
        onClick={openSearch}
      >
        <Search className="size-5" />
      </Button>
      <ThemeToggle />
    </header>
  );
}
