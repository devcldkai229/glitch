"use client";

import { Compass, Search, Users } from "lucide-react";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useRef, useState } from "react";

import { useShell } from "@/components/app-shell/shell-context";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { useShell as useShellAggregate } from "@/hooks/bff/use-shell";
import { useFormat, useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";

type Hit = { kind: "community"; id: string; slug: string; name: string; memberCount: number } | { kind: "discover" };

function SearchDialogBody() {
  const { setSearchOpen } = useShell();
  const communities = useShellAggregate().data?.communities;
  const router = useRouter();
  const t = useT();
  const fmt = useFormat();
  const [query, setQuery] = useState("");
  const [activeIndex, setActiveIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);

  const hits = useMemo<Hit[]>(() => {
    const q = query.trim().toLowerCase();
    const mine = (communities ?? [])
      .filter((c) => !q || c.name.toLowerCase().includes(q) || c.slug.toLowerCase().includes(q))
      .slice(0, 8)
      .map((c) => ({ kind: "community" as const, id: c.id, slug: c.slug, name: c.name, memberCount: c.memberCount }));
    return [...mine, { kind: "discover" }];
  }, [communities, query]);

  useEffect(() => {
    const id = window.requestAnimationFrame(() => inputRef.current?.focus());
    return () => window.cancelAnimationFrame(id);
  }, []);

  function activate(index: number) {
    const hit = hits[index];
    if (!hit) return;
    const joined = hit.kind === "community" && (communities ?? []).some((c) => c.id === hit.id);
    router.push(
      hit.kind === "community"
        ? `/app/communities/${encodeURIComponent(hit.slug || hit.id)}${joined ? "/workspace" : ""}`
        : "/app/discover/communities",
    );
    setSearchOpen(false);
  }

  const noMatch = query.trim() !== "" && hits.length === 1;

  return (
    <>
      <DialogHeader className="sr-only">
        <DialogTitle>{t("nav.search.title")}</DialogTitle>
        <DialogDescription>{t("nav.search.description")}</DialogDescription>
      </DialogHeader>
      <div className="flex items-center gap-2 border-b border-glitch-border px-3">
        <Search className="size-4 shrink-0 text-glitch-muted" aria-hidden />
        <Input
          ref={inputRef}
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            setActiveIndex(0);
          }}
          placeholder={t("nav.searchPlaceholder")}
          className="h-12 border-0 bg-transparent shadow-none focus-visible:ring-0"
          aria-label={t("nav.search.label")}
          aria-controls="shell-search-results"
          aria-activedescendant={hits[activeIndex] ? `shell-search-hit-${activeIndex}` : undefined}
          onKeyDown={(e) => {
            if (e.key === "ArrowDown") {
              e.preventDefault();
              setActiveIndex((i) => Math.min(i + 1, Math.max(hits.length - 1, 0)));
            } else if (e.key === "ArrowUp") {
              e.preventDefault();
              setActiveIndex((i) => Math.max(i - 1, 0));
            } else if (e.key === "Enter") {
              e.preventDefault();
              activate(activeIndex);
            }
          }}
        />
        <kbd className="hidden rounded border border-glitch-border px-1.5 py-0.5 font-mono text-[10px] text-glitch-muted sm:inline">
          ESC
        </kbd>
      </div>
      <div
        id="shell-search-results"
        role="listbox"
        aria-label={t("nav.search.results")}
        className="max-h-72 overflow-y-auto p-2"
      >
        {noMatch ? (
          <p className="px-2 pt-4 pb-2 text-center text-sm text-glitch-muted">
            {t("nav.search.none", { query: query.trim() })}
          </p>
        ) : !query.trim() && (communities ?? []).length === 0 ? (
          <p className="px-2 pt-4 pb-2 text-center text-sm text-glitch-muted">{t("nav.search.hint")}</p>
        ) : null}
        <ul className="flex flex-col gap-0.5">
          {hits.map((hit, index) => (
            <li
              key={hit.kind === "community" ? hit.id : "discover"}
              role="option"
              id={`shell-search-hit-${index}`}
              aria-selected={index === activeIndex}
            >
              <button
                type="button"
                className={cn(
                  "flex w-full items-start gap-3 rounded-lg px-2.5 py-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                  index === activeIndex ? "bg-glitch-accent/10" : "hover:bg-glitch-bg",
                )}
                onClick={() => activate(index)}
                onMouseEnter={() => setActiveIndex(index)}
              >
                {hit.kind === "community" ? (
                  <>
                    <Users className="mt-0.5 size-4 shrink-0 text-glitch-accent" aria-hidden />
                    <span className="min-w-0">
                      <span className="block truncate text-sm font-medium text-glitch-text">{hit.name}</span>
                      <span className="block truncate text-xs text-glitch-muted">
                        {t("nav.search.community", {
                          members: t("nav.membersCount", { count: hit.memberCount, n: fmt.number(hit.memberCount) }),
                        })}
                      </span>
                    </span>
                  </>
                ) : (
                  <>
                    <Compass className="mt-0.5 size-4 shrink-0 text-glitch-accent" aria-hidden />
                    <span className="text-sm text-glitch-text">{t("nav.search.discover")}</span>
                  </>
                )}
              </button>
            </li>
          ))}
        </ul>
      </div>
    </>
  );
}

export function CommandSearch() {
  const { searchOpen, searchSession, setSearchOpen, openSearch } = useShell();

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        openSearch();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [openSearch]);

  return (
    <Dialog open={searchOpen} onOpenChange={setSearchOpen}>
      <DialogContent className="gap-0 overflow-hidden p-0 sm:max-w-xl" showCloseButton={false}>
        {searchOpen ? <SearchDialogBody key={searchSession} /> : null}
      </DialogContent>
    </Dialog>
  );
}
