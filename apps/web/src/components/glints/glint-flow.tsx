"use client";

import Link from "next/link";
import {
  useCallback,
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import {
  ChevronDown,
  ChevronUp,
  MessageCircle,
  Radio,
  Sparkles,
} from "lucide-react";

import {
  CommentsPanel,
  CommentsSheet,
} from "@/components/glints/comments-sheet";
import {
  GlintBody,
  GlintHeader,
  ReactionBar,
} from "@/components/glints/glint-card";
import { ComposerButton } from "@/components/glints/glint-composer";
import { RelayButton } from "@/components/glints/glint-extras";
import { LiveFlow } from "@/components/glints/live-flow";
import { EmptyState, ErrorState } from "@/components/common/states";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import {
  useGlintList,
  useReact,
  type FlowMode,
} from "@/hooks/glints/use-glints";
import { useT } from "@/i18n/provider";
import type { GlintRefs } from "@/lib/glints/types";
import { cn } from "@/lib/utils";

type Tab = Exclude<FlowMode, "latest"> | "live";
const TABS: Tab[] = ["trending", "following", "live"];

/** Wide screens dock the comments beside the Flow; narrow ones use a sheet. */
function useWide() {
  return useSyncExternalStore(
    (cb) => {
      const m = window.matchMedia("(min-width: 1024px)");
      m.addEventListener("change", cb);
      return () => m.removeEventListener("change", cb);
    },
    () => window.matchMedia("(min-width: 1024px)").matches,
    () => true,
  );
}

/**
 * Glint Flow (GL-ADR-038, design §4): one Glint per screen, vertical snap
 * scrolling, swipe or J/K / arrows, L to like, M to mute. Video plays only
 * while its slide is on screen and the tab is visible; sound starts muted.
 */
export function GlintFlow() {
  const t = useT();
  const [tab, setTab] = useState<Tab>("trending");
  const mode: FlowMode = tab === "live" ? "trending" : tab;
  const q = useGlintList("flow", { limit: 10, mode, enabled: tab !== "live" });
  const wide = useWide();
  const react = useReact();
  const [muted, setMuted] = useState(true);
  const [index, setIndex] = useState(0);
  // Comments follow the Glint on screen while the panel is open.
  const [commentsOpen, setCommentsOpen] = useState(false);
  const scroller = useRef<HTMLDivElement>(null);
  const pages = q.data?.pages ?? [];
  const items = pages.flatMap((p) => p.items);
  const refs: GlintRefs = {
    profiles: Object.assign({}, ...pages.map((p) => p.profiles)),
    communities: Object.assign({}, ...pages.map((p) => p.communities)),
    channels: Object.assign({}, ...pages.map((p) => p.channels)),
  };

  const go = useCallback((to: number) => {
    const el = scroller.current?.children[to] as HTMLElement | undefined;
    el?.scrollIntoView({
      behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches
        ? "auto"
        : "smooth",
      block: "start",
    });
  }, []);

  // Track the slide on screen; prefetch the next page near the end.
  useEffect(() => {
    const root = scroller.current;
    if (!root) return;
    const io = new IntersectionObserver(
      (entries) => {
        for (const e of entries) {
          if (e.isIntersecting && e.intersectionRatio > 0.6)
            setIndex(Number((e.target as HTMLElement).dataset.index));
        }
      },
      { root, threshold: [0.6] },
    );
    Array.from(root.children).forEach((c) => io.observe(c));
    return () => io.disconnect();
  }, [items.length]);

  useEffect(() => {
    if (
      items.length &&
      index >= items.length - 3 &&
      q.hasNextPage &&
      !q.isFetchingNextPage
    )
      void q.fetchNextPage();
  }, [index, items.length, q]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement).tagName;
      if (
        tab === "live" ||
        tag === "INPUT" ||
        tag === "TEXTAREA" ||
        (e.target as HTMLElement).isContentEditable ||
        (commentsOpen && !wide)
      )
        return;
      if (e.key === "j" || e.key === "ArrowDown") {
        e.preventDefault();
        go(Math.min(index + 1, items.length - 1));
      } else if (e.key === "k" || e.key === "ArrowUp") {
        e.preventDefault();
        go(Math.max(index - 1, 0));
      } else if (e.key === "m") {
        setMuted((m) => !m);
      } else if (e.key === "l") {
        const g = items[index];
        if (g && g.state === "PUBLISHED")
          react.mutate({
            id: g.id,
            key: "like",
            on: !g.my_reactions.includes("like"),
          });
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [index, items, go, react, commentsOpen, wide, tab]);

  return (
    <div className="flex h-[calc(100svh-4rem)] min-h-0 flex-col lg:h-svh">
      {/* A quiet centred bar: faded words, the current one bold; "+" and go-live sit at the edge. */}
      <header className="relative flex h-12 shrink-0 items-center justify-center px-14">
        <h1 className="sr-only">{t("glints.flow.title")}</h1>
        <div role="radiogroup" aria-label={t("glints.flow.order")} className="flex items-center gap-5 sm:gap-7" data-testid="flow-tabs">
          {TABS.map((m) => (
            <button
              key={m}
              type="button"
              role="radio"
              aria-checked={tab === m}
              onClick={() => {
                setTab(m);
                setIndex(0);
                scroller.current?.scrollTo({ top: 0 });
              }}
              className={cn(
                "relative inline-flex items-center gap-1.5 py-2 text-[15px] tracking-tight outline-none transition-colors focus-visible:rounded-md focus-visible:ring-2 focus-visible:ring-glitch-accent",
                tab === m
                  ? "font-semibold text-glitch-text after:absolute after:inset-x-1/4 after:-bottom-0.5 after:h-0.5 after:rounded-full after:bg-glitch-text"
                  : "font-medium text-glitch-muted/60 hover:text-glitch-muted",
              )}
            >
              {m === "live" ? <span className={cn("live-dot size-1.5 rounded-full", tab === m ? "bg-glitch-danger" : "bg-glitch-danger/60")} aria-hidden /> : null}
              {t(`glints.flow.mode.${m}`)}
            </button>
          ))}
        </div>
        <div className="absolute right-3 flex items-center gap-1">
          {tab === "live" ? (
            <Link
              href="/app/live/studio"
              aria-label={t("live.goLive")}
              title={t("live.goLive")}
              className="grid size-8 place-items-center rounded-full text-glitch-muted outline-none transition hover:bg-glitch-surface-2 hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent"
            >
              <Radio className="size-4" aria-hidden />
            </Link>
          ) : null}
          <ComposerButton preset={{ origin: "PERSONAL" }} iconOnly />
        </div>
      </header>

      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        {tab === "live" ? (
          <LiveFlow />
        ) : q.isLoading ? (
          <div className="mx-auto w-full max-w-xl space-y-3 p-4">
            <Skeleton className="h-10 w-1/2" />
            <Skeleton className="h-[60svh] w-full rounded-2xl" />
          </div>
        ) : q.isError ? (
          <ErrorState onRetry={() => void q.refetch()} />
        ) : items.length === 0 ? (
          <EmptyState
            icon={Sparkles}
            title={t("glints.flow.empty")}
            description={
              mode === "following"
                ? t("glints.flow.emptyFollowing")
                : t("glints.flow.emptyBody")
            }
            action={
              <ComposerButton
                preset={{ origin: "PERSONAL" }}
                label={t("glints.empty.action")}
              />
            }
          />
        ) : (
          <div className="flex min-h-0 flex-1">
            <div className="relative min-h-0 min-w-0 flex-1">
              <div
                ref={scroller}
                className="h-full snap-y snap-mandatory overflow-y-auto overscroll-contain [scrollbar-width:none]"
                aria-label={t("glints.flow.title")}
              >
                {items.map((g, i) => (
                  <section
                    key={g.id}
                    data-index={i}
                    aria-roledescription="slide"
                    aria-label={t("glints.flow.position", {
                      n: i + 1,
                      total: items.length,
                    })}
                    className="flex h-full snap-start items-center justify-center px-3 py-4"
                  >
                    <div className="flex w-full max-w-3xl items-end gap-3">
                      <article className="min-w-0 flex-1 space-y-3 rounded-2xl border border-glitch-border bg-glitch-surface p-4">
                        <GlintHeader g={g} refs={refs} />
                        <GlintBody
                          g={g}
                          refs={refs}
                          active={i === index}
                          mutedVideo={muted}
                          tall
                        />
                      </article>
                      <div className="flex shrink-0 flex-col items-center gap-2 pb-2">
                        <ReactionBar g={g} compact />
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={t("glints.card.comments", {
                            count: g.comment_count,
                          })}
                          aria-pressed={commentsOpen && i === index}
                          onClick={() =>
                            setCommentsOpen((o) => !(o && i === index))
                          }
                        >
                          <MessageCircle aria-hidden />
                        </Button>
                        <span className="text-xs tabular-nums text-glitch-muted">
                          {g.comment_count}
                        </span>
                        <RelayButton g={g} refs={refs} compact />
                      </div>
                    </div>
                  </section>
                ))}
              </div>
              <div className="absolute top-1/2 right-3 hidden -translate-y-1/2 flex-col gap-2 md:flex">
                <Button
                  variant="outline"
                  size="icon"
                  aria-label={t("glints.flow.prev")}
                  disabled={index === 0}
                  onClick={() => go(index - 1)}
                >
                  <ChevronUp aria-hidden />
                </Button>
                <Button
                  variant="outline"
                  size="icon"
                  aria-label={t("glints.flow.next")}
                  disabled={index >= items.length - 1}
                  onClick={() => go(index + 1)}
                >
                  <ChevronDown aria-hidden />
                </Button>
              </div>
            </div>
            {commentsOpen && wide ? (
              <CommentsPanel
                glint={items[index] ?? null}
                onClose={() => setCommentsOpen(false)}
                className="w-96 shrink-0"
              />
            ) : null}
          </div>
        )}
      </div>
      <CommentsSheet
        glint={
          commentsOpen && !wide && tab !== "live"
            ? (items[index] ?? null)
            : null
        }
        onClose={() => setCommentsOpen(false)}
      />
    </div>
  );
}
