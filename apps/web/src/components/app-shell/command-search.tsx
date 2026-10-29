"use client";

import { Hash, Search, Users } from "lucide-react";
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
import { communityById } from "@/data/home/home-fixtures";
import { searchHomeFixtures } from "@/lib/home/search-fixtures";
import { cn } from "@/lib/utils";
import { useFeedUiStore } from "@/stores/feed-ui-store";

function SearchDialogBody() {
  const { dataset, setSearchOpen } = useShell();
  const setCommunityPreviewId = useFeedUiStore(
    (s) => s.setCommunityPreviewId,
  );
  const setDiscussionId = useFeedUiStore((s) => s.setDiscussionId);
  const [query, setQuery] = useState("");
  const [activeIndex, setActiveIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);

  const hits = useMemo(
    () => searchHomeFixtures(dataset, query),
    [dataset, query],
  );

  useEffect(() => {
    const id = window.requestAnimationFrame(() => inputRef.current?.focus());
    return () => window.cancelAnimationFrame(id);
  }, []);

  function activate(index: number) {
    const hit = hits[index];
    if (!hit) return;
    if (hit.kind === "community") {
      setCommunityPreviewId(hit.item.id);
    } else {
      setDiscussionId(hit.item.id);
    }
    setSearchOpen(false);
  }

  return (
    <>
      <DialogHeader className="sr-only">
        <DialogTitle>Search</DialogTitle>
        <DialogDescription>
          Filter sample communities and conversations. Local fixtures only.
        </DialogDescription>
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
          placeholder="Search communities and conversations…"
          className="h-12 border-0 bg-transparent shadow-none focus-visible:ring-0"
          aria-label="Search sample data"
          aria-controls="home-search-results"
          aria-activedescendant={
            hits[activeIndex] ? `home-search-hit-${activeIndex}` : undefined
          }
          onKeyDown={(e) => {
            if (e.key === "ArrowDown") {
              e.preventDefault();
              setActiveIndex((i) =>
                Math.min(i + 1, Math.max(hits.length - 1, 0)),
              );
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
        id="home-search-results"
        role="listbox"
        aria-label="Search results"
        className="max-h-72 overflow-y-auto p-2"
      >
        {!query.trim() ? (
          <p className="px-2 py-6 text-center text-sm text-glitch-muted">
            Type to filter local sample data. Not production search.
          </p>
        ) : hits.length === 0 ? (
          <p className="px-2 py-6 text-center text-sm text-glitch-muted">
            No matches in sample data.
          </p>
        ) : (
          <ul className="flex flex-col gap-0.5">
            {hits.map((hit, index) => {
              if (hit.kind === "community") {
                return (
                  <li
                    key={`c-${hit.item.id}`}
                    role="option"
                    id={`home-search-hit-${index}`}
                    aria-selected={index === activeIndex}
                  >
                    <button
                      type="button"
                      className={cn(
                        "flex w-full items-start gap-3 rounded-lg px-2.5 py-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                        index === activeIndex
                          ? "bg-glitch-accent/10"
                          : "hover:bg-glitch-bg",
                      )}
                      onClick={() => activate(index)}
                      onMouseEnter={() => setActiveIndex(index)}
                    >
                      <Users
                        className="mt-0.5 size-4 shrink-0 text-glitch-accent"
                        aria-hidden
                      />
                      <span className="min-w-0">
                        <span className="block truncate text-sm font-medium text-glitch-text">
                          {hit.item.name}
                        </span>
                        <span className="block truncate text-xs text-glitch-muted">
                          Community · {hit.item.category}
                        </span>
                      </span>
                    </button>
                  </li>
                );
              }
              const community = communityById(dataset, hit.item.communityId);
              return (
                <li
                  key={`v-${hit.item.id}`}
                  role="option"
                  id={`home-search-hit-${index}`}
                  aria-selected={index === activeIndex}
                >
                  <button
                    type="button"
                    className={cn(
                      "flex w-full items-start gap-3 rounded-lg px-2.5 py-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                      index === activeIndex
                        ? "bg-glitch-accent/10"
                        : "hover:bg-glitch-bg",
                    )}
                    onClick={() => activate(index)}
                    onMouseEnter={() => setActiveIndex(index)}
                  >
                    <Hash
                      className="mt-0.5 size-4 shrink-0 text-glitch-accent"
                      aria-hidden
                    />
                    <span className="min-w-0">
                      <span className="block truncate text-sm font-medium text-glitch-text">
                        #{hit.item.channelName}
                        {community ? (
                          <span className="font-normal text-glitch-muted">
                            {" "}
                            · {community.name}
                          </span>
                        ) : null}
                      </span>
                      <span className="block truncate text-xs text-glitch-muted">
                        {hit.item.authorName}: {hit.item.messagePreview}
                      </span>
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
        )}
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
      <DialogContent
        className="gap-0 overflow-hidden p-0 sm:max-w-xl"
        showCloseButton={false}
      >
        {searchOpen ? <SearchDialogBody key={searchSession} /> : null}
      </DialogContent>
    </Dialog>
  );
}
