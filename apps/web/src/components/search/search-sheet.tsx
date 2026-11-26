"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useInfiniteQuery } from "@tanstack/react-query";
import { Loader2, Paperclip, Search, Sparkles, Square, ThumbsDown, ThumbsUp } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import type { ChannelNode, CommunityWorld } from "@/data/community/types";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import {
  askStream,
  type AskDone,
  type EvidenceItem,
  type FallbackHit,
  searchMessages,
  type SearchFilters,
  sendAskFeedback,
} from "@/lib/search/api";
import { splitCitations } from "@/lib/search/sse";
import { cn } from "@/lib/utils";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

type Mode = "search" | "ask";

function useDebounced<T>(value: T, ms: number): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const id = window.setTimeout(() => setV(value), ms);
    return () => window.clearTimeout(id);
  }, [value, ms]);
  return v;
}

/** Jump to a message: same channel → load around it; other channel → navigate. */
function useGoToMessage(community: CommunityWorld, channelId: string, close: () => void) {
  const router = useRouter();
  const loadAround = useCommunityWorkspaceStore((s) => s.loadAroundMessage);
  const jumpToMessage = useCommunityWorkspaceStore((s) => s.jumpToMessage);
  return async (targetChannelId: string, messageId: string, seq: number) => {
    close();
    if (targetChannelId === channelId) {
      if (!document.getElementById(`msg-${messageId}`)) await loadAround(community.id, channelId, seq);
      window.setTimeout(() => jumpToMessage(messageId), 120);
      return;
    }
    router.push(`/app/communities/${community.slug}/channels/${targetChannelId}?seq=${seq}#msg-${messageId}`);
  };
}

export function SearchSheet({
  open,
  onOpenChange,
  community,
  channel,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  community: CommunityWorld;
  channel: ChannelNode;
}) {
  const t = useT();
  const [mode, setMode] = useState<Mode>("search");
  const close = () => onOpenChange(false);
  const goTo = useGoToMessage(community, channel.id, close);

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent side="right" className="w-full gap-0 sm:max-w-md">
        <SheetHeader className="border-b border-glitch-border/70">
          <SheetTitle className="font-display">{t("search.title")}</SheetTitle>
          <SheetDescription>{t("search.description", { community: community.name })}</SheetDescription>
          <Tabs defaultValue="search" value={mode} onValueChange={(v) => setMode(v as Mode)} className="mt-2">
            <TabsList>
              <TabsTrigger value="search">
                <Search className="mr-1 inline size-3.5" aria-hidden />
                {t("search.tabSearch")}
              </TabsTrigger>
              <TabsTrigger value="ask">
                <Sparkles className="mr-1 inline size-3.5" aria-hidden />
                {t("search.tabAsk")}
              </TabsTrigger>
            </TabsList>
          </Tabs>
        </SheetHeader>
        <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
          {mode === "search" ? (
            <SearchTab community={community} channel={channel} goTo={goTo} />
          ) : (
            <AskTab community={community} goTo={goTo} />
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}

type GoTo = (channelId: string, messageId: string, seq: number) => Promise<void>;

function useLabels(communityId: string) {
  const bundle = useCommunityWorkspaceStore((s) => s.bundles[communityId]);
  return useMemo(() => {
    const channels = new Map((bundle?.channels ?? []).map((c) => [c.id, c.name]));
    const members = new Map((bundle?.members ?? []).map((m) => [m.id, m.displayName]));
    return {
      channel: (id: string) => channels.get(id) ?? "…",
      member: (id: string | null) => (id ? (members.get(id) ?? null) : null),
    };
  }, [bundle]);
}

function SearchTab({ community, channel, goTo }: { community: CommunityWorld; channel: ChannelNode; goTo: GoTo }) {
  const t = useT();
  const fmt = useFormat();
  const labels = useLabels(community.id);
  const [q, setQ] = useState("");
  const [scope, setScope] = useState<"channel" | "all">("all");
  const [hasAttachment, setHasAttachment] = useState(false);
  const query = useDebounced(q.trim(), 300);
  const filters: SearchFilters = { channelId: scope === "channel" ? channel.id : undefined, hasAttachment };

  const res = useInfiniteQuery({
    queryKey: ["search", community.id, query, filters.channelId ?? "", hasAttachment],
    queryFn: ({ pageParam, signal }) => searchMessages(community.id, query, filters, pageParam, signal),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.next_cursor,
    enabled: query.length > 0,
    staleTime: 15_000,
    retry: (count, err) => !(err instanceof BffError && err.status < 500) && count < 1,
  });
  const items = res.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <div className="flex flex-col gap-3">
      <label className="sr-only" htmlFor="search-q">{t("search.inputLabel")}</label>
      <Input
        id="search-q"
        autoFocus
        value={q}
        maxLength={256}
        onChange={(e) => setQ(e.target.value)}
        placeholder={t("search.placeholder")}
      />
      <div className="flex flex-wrap gap-1.5" role="group" aria-label={t("search.filters")}>
        <Chip active={scope === "all"} onClick={() => setScope("all")}>{t("search.scopeAll")}</Chip>
        <Chip active={scope === "channel"} onClick={() => setScope("channel")}>
          {t("search.scopeChannel", { channel: channel.name })}
        </Chip>
        <Chip active={hasAttachment} onClick={() => setHasAttachment((v) => !v)}>
          <Paperclip className="mr-1 inline size-3" aria-hidden />
          {t("search.hasAttachment")}
        </Chip>
      </div>

      {!query ? (
        <p className="py-8 text-center text-sm text-glitch-muted">{t("search.hint")}</p>
      ) : res.isPending ? (
        <p className="flex items-center justify-center gap-2 py-8 text-sm text-glitch-muted" role="status">
          <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden />
          {t("search.searching")}
        </p>
      ) : res.isError ? (
        <div className="flex flex-col items-center gap-2 py-8 text-center">
          <p className="text-sm text-glitch-text">
            {res.error instanceof BffError && res.error.status === 429 ? t("search.rateLimited") : t("search.error")}
          </p>
          <Button size="sm" variant="outline" onClick={() => void res.refetch()}>{t("common.retry")}</Button>
        </div>
      ) : items.length === 0 ? (
        <p className="py-8 text-center text-sm text-glitch-muted">{t("search.empty", { q: query })}</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {items.map((hit) => (
            <li key={hit.message_id}>
              <button
                type="button"
                onClick={() => void goTo(hit.channel_id, hit.message_id, hit.seq)}
                className="w-full rounded-xl border border-glitch-border/60 bg-glitch-bg/40 p-3 text-left transition-colors hover:border-glitch-accent/60 focus-visible:outline-2 focus-visible:outline-glitch-accent"
              >
                <p className="flex items-center gap-1.5 text-[11px] text-glitch-muted">
                  <span className="font-medium text-glitch-text">#{labels.channel(hit.channel_id)}</span>
                  {labels.member(hit.author_id) ? <span>· {labels.member(hit.author_id)}</span> : null}
                  <span>· {fmt.dateTime(hit.created_at)}</span>
                </p>
                <p className="mt-1 text-sm leading-relaxed text-glitch-text">
                  {hit.snippet.map((s, i) =>
                    s.hl ? (
                      <mark key={i} className="rounded bg-glitch-accent/25 px-0.5 text-glitch-text">{s.text}</mark>
                    ) : (
                      <span key={i}>{s.text}</span>
                    ),
                  )}
                </p>
              </button>
            </li>
          ))}
          {res.hasNextPage ? (
            <li className="pt-1 text-center">
              <Button size="sm" variant="ghost" disabled={res.isFetchingNextPage} onClick={() => void res.fetchNextPage()}>
                {res.isFetchingNextPage ? t("search.loadingMore") : t("search.loadMore")}
              </Button>
            </li>
          ) : null}
        </ul>
      )}
    </div>
  );
}

function Chip({ active, onClick, children }: { active: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={onClick}
      className={cn(
        "rounded-full border px-2.5 py-1 text-[11px] transition-colors",
        active
          ? "border-glitch-accent bg-glitch-accent/15 text-glitch-text"
          : "border-glitch-border/70 text-glitch-muted hover:text-glitch-text",
      )}
    >
      {children}
    </button>
  );
}

type AskStatus = "idle" | "streaming" | "done" | "error";

function AskTab({ community, goTo }: { community: CommunityWorld; goTo: GoTo }) {
  const t = useT();
  const fmt = useFormat();
  const can = useMessagingCan();
  const labels = useLabels(community.id);
  const [question, setQuestion] = useState("");
  const [status, setStatus] = useState<AskStatus>("idle");
  const [askId, setAskId] = useState<string | null>(null);
  const [evidence, setEvidence] = useState<EvidenceItem[]>([]);
  const [answer, setAnswer] = useState("");
  const [done, setDone] = useState<AskDone | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [rated, setRated] = useState<1 | -1 | null>(null);
  const abortRef = useRef<AbortController | null>(null);

  useEffect(() => () => abortRef.current?.abort(), []);

  async function submit() {
    const q = question.trim();
    if (!q || status === "streaming") return;
    abortRef.current?.abort();
    const ctrl = new AbortController();
    abortRef.current = ctrl;
    setStatus("streaming");
    setAskId(null);
    setEvidence([]);
    setAnswer("");
    setDone(null);
    setError(null);
    setRated(null);
    try {
      await askStream(
        { community_id: community.id, question: q },
        {
          onMeta: (m) => setAskId(m.ask_id),
          onEvidence: setEvidence,
          onDelta: (text) => setAnswer((a) => a + text),
          onDone: setDone,
        },
        ctrl.signal,
      );
      setStatus("done");
    } catch (err) {
      if (ctrl.signal.aborted) {
        setDone({ state: "CANCELLED" });
        setStatus("done");
        return;
      }
      setError(err instanceof BffError && err.status === 429 ? t("search.rateLimited") : t("search.askError"));
      setStatus("error");
    }
  }

  function stop() {
    abortRef.current?.abort();
  }

  async function rate(r: 1 | -1) {
    if (!askId) return;
    setRated(r);
    try {
      await sendAskFeedback(askId, r);
    } catch {
      setRated(null);
    }
  }

  const byRef = new Map(evidence.map((e) => [e.id, e]));
  const state = done?.state;
  const showAnswer = answer && (status === "streaming" || state === "ANSWERED");

  return (
    <div className="flex flex-col gap-3">
      <form
        className="flex flex-col gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <label className="sr-only" htmlFor="ask-q">{t("search.askLabel")}</label>
        <Textarea
          id="ask-q"
          value={question}
          maxLength={500}
          rows={3}
          onChange={(e) => setQuestion(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.shiftKey) {
              e.preventDefault();
              void submit();
            }
          }}
          placeholder={t("search.askPlaceholder")}
        />
        <div className="flex items-center justify-between gap-2">
          <p className="text-[11px] text-glitch-muted">{t("search.askScope")}</p>
          {status === "streaming" ? (
            <Button type="button" size="sm" variant="outline" onClick={stop}>
              <Square className="mr-1 size-3" aria-hidden />
              {t("search.stop")}
            </Button>
          ) : (
            <Button type="submit" size="sm" disabled={!question.trim()}>
              <Sparkles className="mr-1 size-3.5" aria-hidden />
              {t("search.ask")}
            </Button>
          )}
        </div>
      </form>

      {status === "streaming" && evidence.length === 0 ? (
        <p className="flex items-center gap-2 text-sm text-glitch-muted" role="status">
          <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden />
          {t("search.finding")}
        </p>
      ) : null}

      {error ? (
        <div className="rounded-xl border border-glitch-border/60 p-3 text-sm text-glitch-text">
          {error}
          <Button size="sm" variant="outline" className="ml-2" onClick={() => void submit()}>{t("common.retry")}</Button>
        </div>
      ) : null}

      {showAnswer ? (
        <section aria-live="polite" className="rounded-xl border border-glitch-accent/40 bg-glitch-accent/5 p-3">
          <p className="mb-1.5 flex items-center gap-1 text-[11px] font-medium text-glitch-accent">
            <Sparkles className="size-3" aria-hidden />
            {t("search.aiLabel")}
          </p>
          <p className="text-sm leading-relaxed whitespace-pre-wrap text-glitch-text">
            {splitCitations(answer).map((part, i) => {
              if (part.kind === "text") return <span key={i}>{part.text}</span>;
              const ev = byRef.get(part.ref);
              return ev ? (
                <button
                  key={i}
                  type="button"
                  onClick={() => void goTo(ev.channel_id, ev.message_id, ev.seq)}
                  className="mx-0.5 rounded bg-glitch-accent/20 px-1 align-baseline text-[11px] font-semibold text-glitch-accent hover:bg-glitch-accent/30"
                  aria-label={t("search.openSource", { ref: part.ref })}
                >
                  {part.ref.slice(1)}
                </button>
              ) : null;
            })}
            {status === "streaming" ? <span className="ml-0.5 inline-block w-2 animate-pulse">▍</span> : null}
          </p>
          {state === "ANSWERED" && askId ? (
            <div className="mt-2 flex items-center gap-1 text-[11px] text-glitch-muted">
              {done?.cached ? <span className="mr-auto">{t("search.cached")}</span> : <span className="mr-auto" />}
              <span>{t("search.helpful")}</span>
              <Button size="icon-sm" variant={rated === 1 ? "secondary" : "ghost"} aria-label={t("search.helpfulYes")}
                aria-pressed={rated === 1} onClick={() => void rate(1)}>
                <ThumbsUp className="size-3.5" />
              </Button>
              <Button size="icon-sm" variant={rated === -1 ? "secondary" : "ghost"} aria-label={t("search.helpfulNo")}
                aria-pressed={rated === -1} onClick={() => void rate(-1)}>
                <ThumbsDown className="size-3.5" />
              </Button>
            </div>
          ) : null}
        </section>
      ) : null}

      {state && state !== "ANSWERED" ? (
        <StateNotice done={done!} canManage={can("MANAGE_COMMUNITY") || can("ADMINISTRATOR")} slug={community.slug} />
      ) : null}

      {evidence.length > 0 ? (
        <section>
          <h3 className="mb-1.5 text-xs font-medium tracking-wide text-glitch-muted uppercase">{t("search.sources")}</h3>
          <ol className="flex flex-col gap-1.5">
            {evidence.map((e) => (
              <li key={e.id}>
                <button
                  type="button"
                  onClick={() => void goTo(e.channel_id, e.message_id, e.seq)}
                  className="w-full rounded-lg border border-glitch-border/60 p-2 text-left hover:border-glitch-accent/60"
                >
                  <p className="text-[11px] text-glitch-muted">
                    <span className="font-semibold text-glitch-accent">{e.id.slice(1)}</span>
                    {" · #"}{labels.channel(e.channel_id)} · {fmt.dateTime(e.created_at)}
                  </p>
                  <p className="mt-0.5 line-clamp-2 text-xs text-glitch-text">{e.snippet}</p>
                </button>
              </li>
            ))}
          </ol>
        </section>
      ) : null}

      {done?.fallback_hits && done.fallback_hits.length > 0 ? (
        <FallbackList hits={done.fallback_hits} goTo={goTo} channelName={labels.channel} />
      ) : null}
    </div>
  );
}

function StateNotice({ done, canManage, slug }: { done: AskDone; canManage: boolean; slug: string }) {
  const t = useT();
  const key =
    done.state === "DENIED"
      ? "search.stateDenied"
      : done.state === "ABSTAINED"
        ? "search.stateAbstained"
        : done.state === "CANCELLED"
          ? "search.stateCancelled"
          : done.reason === "MODEL_BUSY"
            ? "search.stateBusy"
            : done.reason === "BUDGET_EXCEEDED"
              ? "search.stateBudget"
              : "search.stateFailed";
  return (
    <div className="rounded-xl border border-glitch-border/60 bg-glitch-surface/30 p-3 text-sm text-glitch-text" role="status">
      {t(key)}
      {done.state === "DENIED" && canManage ? (
        <Link href={`/app/communities/${slug}/settings/ai`} className="ml-1 text-glitch-accent underline underline-offset-2">
          {t("search.enableAi")}
        </Link>
      ) : null}
    </div>
  );
}

function FallbackList({ hits, goTo, channelName }: { hits: FallbackHit[]; goTo: GoTo; channelName: (id: string) => string }) {
  const t = useT();
  return (
    <section>
      <h3 className="mb-1.5 text-xs font-medium tracking-wide text-glitch-muted uppercase">{t("search.related")}</h3>
      <ul className="flex flex-col gap-1.5">
        {hits.map((h) => (
          <li key={h.message_id}>
            <button
              type="button"
              onClick={() => void goTo(h.channel_id, h.message_id, h.seq)}
              className="w-full rounded-lg border border-glitch-border/60 p-2 text-left hover:border-glitch-accent/60"
            >
              <p className="text-[11px] text-glitch-muted">#{channelName(h.channel_id)}</p>
              <p className="mt-0.5 line-clamp-2 text-xs text-glitch-text">{h.snippet}</p>
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}
