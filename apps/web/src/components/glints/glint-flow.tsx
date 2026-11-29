"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { ChevronDown, ChevronUp, MessageCircle, Sparkles, Volume2, VolumeX } from "lucide-react";

import { CommentsSheet } from "@/components/glints/comments-sheet";
import { GlintBody, GlintHeader, ReactionBar } from "@/components/glints/glint-card";
import { ComposerButton } from "@/components/glints/glint-composer";
import { RelayButton } from "@/components/glints/glint-extras";
import { EmptyState, ErrorState } from "@/components/common/states";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useGlintList, useReact, type FlowMode } from "@/hooks/glints/use-glints";
import { useT } from "@/i18n/provider";
import type { Glint, GlintRefs } from "@/lib/glints/types";
import { cn } from "@/lib/utils";

const MODES: FlowMode[] = ["trending", "following", "latest"];

/**
 * Glint Flow (GL-ADR-038, design §4): one Glint per screen, vertical snap
 * scrolling, swipe or J/K / arrows, L to like, M to mute. Video plays only
 * while its slide is on screen and the tab is visible; sound starts muted.
 */
export function GlintFlow() {
  const t = useT();
  const [mode, setMode] = useState<FlowMode>("trending");
  const q = useGlintList("flow", { limit: 10, mode });
  const react = useReact();
  const [muted, setMuted] = useState(true);
  const [index, setIndex] = useState(0);
  const [comments, setComments] = useState<Glint | null>(null);
  const scroller = useRef<HTMLDivElement>(null);
  const pages = q.data?.pages ?? [];
  const items = pages.flatMap((p) => p.items);
  const refs: GlintRefs = {
    profiles: Object.assign({}, ...pages.map((p) => p.profiles)),
    communities: Object.assign({}, ...pages.map((p) => p.communities)),
    channels: Object.assign({}, ...pages.map((p) => p.channels)),
  };

  const go = useCallback(
    (to: number) => {
      const el = scroller.current?.children[to] as HTMLElement | undefined;
      el?.scrollIntoView({ behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth", block: "start" });
    },
    [],
  );

  // Track the slide on screen; prefetch the next page near the end.
  useEffect(() => {
    const root = scroller.current;
    if (!root) return;
    const io = new IntersectionObserver(
      (entries) => {
        for (const e of entries) {
          if (e.isIntersecting && e.intersectionRatio > 0.6) setIndex(Number((e.target as HTMLElement).dataset.index));
        }
      },
      { root, threshold: [0.6] },
    );
    Array.from(root.children).forEach((c) => io.observe(c));
    return () => io.disconnect();
  }, [items.length]);

  useEffect(() => {
    if (items.length && index >= items.length - 3 && q.hasNextPage && !q.isFetchingNextPage) void q.fetchNextPage();
  }, [index, items.length, q]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement).tagName;
      if (tag === "INPUT" || tag === "TEXTAREA" || (e.target as HTMLElement).isContentEditable || comments) return;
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
        if (g && g.state === "PUBLISHED") react.mutate({ id: g.id, key: "like", on: !g.my_reactions.includes("like") });
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [index, items, go, react, comments]);

  return (
    <div className="flex h-[calc(100svh-4rem)] min-h-0 flex-col lg:h-svh">
      <header className="flex items-center justify-between gap-3 border-b border-glitch-border/70 px-4 py-3">
        <div className="min-w-0">
          <h1 className="font-display text-lg font-semibold text-glitch-text">{t("glints.flow.title")}</h1>
          <p className="hidden text-xs text-glitch-muted sm:block">{t("glints.flow.keys")}</p>
        </div>
        <div className="flex items-center gap-2">
          <div role="radiogroup" aria-label={t("glints.flow.order")} className="flex rounded-lg border border-glitch-border p-0.5">
            {MODES.map((m) => (
              <button
                key={m}
                type="button"
                role="radio"
                aria-checked={mode === m}
                onClick={() => {
                  setMode(m);
                  setIndex(0);
                  scroller.current?.scrollTo({ top: 0 });
                }}
                className={cn(
                  "rounded-md px-2.5 py-1 text-xs outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                  mode === m ? "bg-glitch-accent/15 text-glitch-text" : "text-glitch-muted hover:text-glitch-text",
                )}
              >
                {t(`glints.flow.mode.${m}`)}
              </button>
            ))}
          </div>
          <Button variant="outline" size="icon-sm" aria-pressed={!muted} aria-label={muted ? t("glints.flow.unmute") : t("glints.flow.mute")} onClick={() => setMuted((m) => !m)}>
            {muted ? <VolumeX aria-hidden /> : <Volume2 aria-hidden />}
          </Button>
          <ComposerButton preset={{ origin: "PERSONAL" }} />
        </div>
      </header>

      {q.isLoading ? (
        <div className="mx-auto w-full max-w-xl space-y-3 p-4">
          <Skeleton className="h-10 w-1/2" />
          <Skeleton className="h-[60svh] w-full rounded-2xl" />
        </div>
      ) : q.isError ? (
        <ErrorState onRetry={() => void q.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState icon={Sparkles} title={t("glints.flow.empty")} description={mode === "following" ? t("glints.flow.emptyFollowing") : t("glints.flow.emptyBody")} action={<ComposerButton preset={{ origin: "PERSONAL" }} label={t("glints.empty.action")} />} />
      ) : (
        <div className="relative min-h-0 flex-1">
          <div ref={scroller} className="h-full snap-y snap-mandatory overflow-y-auto overscroll-contain [scrollbar-width:none]" aria-label={t("glints.flow.title")}>
            {items.map((g, i) => (
              <section
                key={g.id}
                data-index={i}
                aria-roledescription="slide"
                aria-label={t("glints.flow.position", { n: i + 1, total: items.length })}
                className="flex h-full snap-start items-center justify-center px-3 py-4"
              >
                <div className="flex w-full max-w-3xl items-end gap-3">
                  <article className="min-w-0 flex-1 space-y-3 rounded-2xl border border-glitch-border bg-glitch-surface p-4">
                    <GlintHeader g={g} refs={refs} />
                    <GlintBody g={g} refs={refs} active={i === index} mutedVideo={muted} tall />
                  </article>
                  <div className="flex shrink-0 flex-col items-center gap-2 pb-2">
                    <ReactionBar g={g} compact />
                    <Button variant="ghost" size="icon" aria-label={t("glints.card.comments", { count: g.comment_count })} onClick={() => setComments(g)}>
                      <MessageCircle aria-hidden />
                    </Button>
                    <span className="text-xs tabular-nums text-glitch-muted">{g.comment_count}</span>
                    <RelayButton g={g} refs={refs} compact />
                  </div>
                </div>
              </section>
            ))}
          </div>
          <div className="absolute top-1/2 right-3 hidden -translate-y-1/2 flex-col gap-2 md:flex">
            <Button variant="outline" size="icon" aria-label={t("glints.flow.prev")} disabled={index === 0} onClick={() => go(index - 1)}>
              <ChevronUp aria-hidden />
            </Button>
            <Button variant="outline" size="icon" aria-label={t("glints.flow.next")} disabled={index >= items.length - 1} onClick={() => go(index + 1)}>
              <ChevronDown aria-hidden />
            </Button>
          </div>
        </div>
      )}
      <CommentsSheet glint={comments} onClose={() => setComments(null)} />
    </div>
  );
}
