"use client";

import { useInfiniteQuery, useQuery, useQueryClient } from "@tanstack/react-query";
import { BookOpen, Bot, Search } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { EmptyState, ErrorState } from "@/components/common/states";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import {
  getQaConfig,
  listKnowledgeCards,
  patchKnowledgeCard,
  putQaConfig,
  qaStats,
  type CardStatus,
  type KnowledgeCardWire,
  type QaConfigWire,
  type QaMode,
} from "@/lib/qa/api";
import { parseTags } from "@/lib/qa/assistant";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

const MODES: QaMode[] = ["OFF", "SUGGEST", "PUBLIC_REPLY"];
const STATUSES: CardStatus[] = ["PUBLISHED", "NEEDS_REVIEW", "STALE", "DRAFT", "ARCHIVED"];
const SELECT = "rounded-lg border border-glitch-border bg-glitch-bg px-2.5 py-1.5 text-sm text-glitch-text disabled:opacity-60";

/**
 * Q&A assistant settings (AI-3): per-channel mode, the last 30 days of
 * numbers and the knowledge library. Q&A re-checks every permission
 * (MANAGE_CHANNELS for modes, MANAGE_MESSAGES for cards, MANAGE_COMMUNITY
 * for stats); the bits here only decide what to show.
 */
export function CommunityQaSettings({ community }: { community: CommunityWorld }) {
  const t = useT();
  const { can } = useLiveCommunityGate();
  return (
    <div className="mx-auto max-w-3xl space-y-8 px-4 py-6 sm:px-6">
      <div>
        <h1 className="flex items-center gap-2 font-display text-2xl font-semibold text-glitch-text">
          <Bot className="size-5 text-glitch-accent" aria-hidden />
          {t("qa.settings.title")}
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">{t("qa.settings.subtitle")}</p>
        <p className="mt-2 text-xs text-glitch-muted">
          {t("qa.settings.aiHint")}{" "}
          <Link href={`/app/communities/${community.slug}/settings/ai`} className="text-glitch-accent underline-offset-2 hover:underline">
            {t("qa.settings.aiLink")}
          </Link>
        </p>
      </div>
      {can("MANAGE_COMMUNITY") ? <QaStatsPanel communityId={community.id} /> : null}
      {can("MANAGE_CHANNELS") ? <ChannelModes communityId={community.id} /> : null}
      <KnowledgeLibrary communityId={community.id} canReview={can("MANAGE_MESSAGES")} />
    </div>
  );
}

function QaStatsPanel({ communityId }: { communityId: string }) {
  const t = useT();
  const fmt = useFormat();
  const q = useQuery({
    queryKey: ["qa", "stats", communityId],
    queryFn: () => qaStats(communityId, new Date(Date.now() - 30 * 86_400_000).toISOString()),
    retry: false,
  });
  if (q.isError) return <ErrorState compact title={t("qa.stats.loadFailed")} onRetry={() => void q.refetch()} />;
  const s = q.data;
  const cells: [string, number | undefined][] = [
    ["questions", s?.questions],
    ["suggested", s?.suggested],
    ["publicReplies", s?.public_replies],
    ["resolved", s?.resolved],
    ["helpful", s?.helpful],
    ["notHelpful", s?.not_helpful],
    ["cards", s?.cards_published],
    ["review", s?.cards_review],
  ];
  return (
    <section aria-labelledby="qa-stats">
      <h2 id="qa-stats" className="text-sm font-medium text-glitch-text">{t("qa.stats.title")}</h2>
      <dl className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-4">
        {cells.map(([key, value]) => (
          <div key={key} className="rounded-xl border border-glitch-border/70 px-3 py-2.5">
            <dt className="text-[11px] text-glitch-muted">{t(`qa.stats.${key}`)}</dt>
            <dd className="mt-0.5 font-display text-xl font-semibold tabular-nums text-glitch-text">
              {value === undefined ? "—" : fmt.number(value)}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

function ChannelModes({ communityId }: { communityId: string }) {
  const t = useT();
  const channels = useCommunityWorkspaceStore((s) => s.bundles[communityId]?.channels ?? []);
  const text = channels.filter((c) => c.state === "ACTIVE" && (c.channelType === "TEXT" || c.channelType === "ANNOUNCEMENT"));
  return (
    <section aria-labelledby="qa-channels">
      <h2 id="qa-channels" className="text-sm font-medium text-glitch-text">{t("qa.settings.channelsTitle")}</h2>
      <p className="mt-1 text-xs text-glitch-muted">{t("qa.settings.channelsHint")}</p>
      {text.length === 0 ? (
        <p className="mt-3 text-sm text-glitch-muted">{t("qa.settings.noChannels")}</p>
      ) : (
        <ul className="mt-3 divide-y divide-glitch-border/50 rounded-xl border border-glitch-border/70">
          {text.map((c) => (
            <ChannelModeRow key={c.id} channelId={c.id} name={c.name} />
          ))}
        </ul>
      )}
    </section>
  );
}

function ChannelModeRow({ channelId, name }: { channelId: string; name: string }) {
  const t = useT();
  const q = useQuery({ queryKey: ["qa", "config", channelId], queryFn: () => getQaConfig(channelId), retry: false });
  return (
    <li className="px-4 py-3">
      {q.isLoading ? (
        <p className="text-sm text-glitch-muted">#{name} · {t("common.loading")}</p>
      ) : q.isError || !q.data ? (
        <div className="flex items-center justify-between gap-3 text-sm">
          <span className="truncate text-glitch-text">#{name}</span>
          <span className="flex items-center gap-2 text-xs text-glitch-muted">
            {q.error instanceof BffError && q.error.status === 403 ? t("qa.settings.noAccess") : t("qa.settings.loadFailed")}
            <Button size="sm" variant="ghost" className="h-7 text-xs" onClick={() => void q.refetch()}>{t("common.retry")}</Button>
          </span>
        </div>
      ) : (
        <ChannelModeForm key={q.data.version} name={name} config={q.data} />
      )}
    </li>
  );
}

function ChannelModeForm({ name, config }: { name: string; config: QaConfigWire }) {
  const t = useT();
  const queryClient = useQueryClient();
  const [mode, setMode] = useState<QaMode>(config.mode);
  const [minConfidence, setMinConfidence] = useState(config.min_confidence);
  const [delay, setDelay] = useState(config.public_delay_s);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const dirty = mode !== config.mode || minConfidence !== config.min_confidence || delay !== config.public_delay_s;
  const key = ["qa", "config", config.channel_id];

  async function save() {
    setBusy(true);
    setNotice(null);
    try {
      const next = await putQaConfig(
        config.channel_id,
        { mode, min_confidence: minConfidence, public_delay_s: delay },
        config.version,
      );
      queryClient.setQueryData(key, next);
      setNotice(t("qa.settings.saved"));
    } catch (e) {
      const code = e instanceof BffError ? e.code : "";
      if (e instanceof BffError && e.status === 412) {
        setNotice(t("qa.settings.conflict"));
        void queryClient.invalidateQueries({ queryKey: key });
      } else {
        setNotice(code === "ai_disabled" ? t("qa.settings.aiDisabled") : t("qa.settings.saveFailed"));
      }
    } finally {
      setBusy(false);
    }
  }

  const id = `qa-${config.channel_id}`;
  return (
    <div className="flex flex-wrap items-end gap-3">
      <label htmlFor={`${id}-mode`} className="min-w-32 flex-1 truncate pb-1.5 text-sm text-glitch-text">#{name}</label>
      <select id={`${id}-mode`} aria-label={t("qa.settings.modeLabel", { name })} className={SELECT} value={mode} disabled={busy}
        onChange={(e) => setMode(e.target.value as QaMode)}>
        {MODES.map((m) => (
          <option key={m} value={m}>{t(`qa.settings.mode.${m}`)}</option>
        ))}
      </select>
      {mode !== "OFF" ? (
        <label className="space-y-1 text-[11px] text-glitch-muted">
          <span className="block">{t("qa.settings.minConfidence")}</span>
          <select className={SELECT} value={minConfidence} disabled={busy} onChange={(e) => setMinConfidence(Number(e.target.value))}>
            {[0.5, 0.6, 0.7, 0.8, 0.9].concat(
              [0.5, 0.6, 0.7, 0.8, 0.9].includes(config.min_confidence) ? [] : [config.min_confidence],
            ).map((v) => (
              <option key={v} value={v}>{Math.round(v * 100)}%</option>
            ))}
          </select>
        </label>
      ) : null}
      {mode === "PUBLIC_REPLY" ? (
        <label className="space-y-1 text-[11px] text-glitch-muted">
          <span className="block">{t("qa.settings.delay")}</span>
          <Input type="number" min={0} max={3600} step={30} value={delay} disabled={busy} className="h-8 w-24"
            onChange={(e) => setDelay(Math.max(0, Math.min(3600, Math.round(Number(e.target.value) || 0))))} />
        </label>
      ) : null}
      <Button type="button" size="sm" className="h-8" disabled={busy || !dirty} onClick={() => void save()}>
        {t("qa.settings.save")}
      </Button>
      {notice ? <p className="w-full text-xs text-glitch-muted" role="status">{notice}</p> : null}
    </div>
  );
}

function KnowledgeLibrary({ communityId, canReview }: { communityId: string; canReview: boolean }) {
  const t = useT();
  const [query, setQuery] = useState("");
  const [submitted, setSubmitted] = useState("");
  const [status, setStatus] = useState<CardStatus>("PUBLISHED");
  const lib = useInfiniteQuery({
    queryKey: ["qa", "cards", communityId, status, submitted],
    queryFn: ({ pageParam }) => listKnowledgeCards(communityId, { status, q: submitted, cursor: pageParam }),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.next_cursor,
    retry: false,
  });
  const cards = lib.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <section aria-labelledby="qa-library">
      <h2 id="qa-library" className="flex items-center gap-2 text-sm font-medium text-glitch-text">
        <BookOpen className="size-4 text-glitch-accent" aria-hidden />
        {t("qa.library.title")}
      </h2>
      <p className="mt-1 text-xs text-glitch-muted">{t("qa.library.hint")}</p>
      <form
        className="mt-3 flex flex-wrap gap-2"
        role="search"
        onSubmit={(e) => {
          e.preventDefault();
          setSubmitted(query.trim());
        }}
      >
        <div className="relative min-w-48 flex-1">
          <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-glitch-muted" aria-hidden />
          <Input value={query} maxLength={100} onChange={(e) => setQuery(e.target.value)} placeholder={t("qa.library.search")}
            aria-label={t("qa.library.search")} className="pl-8" />
        </div>
        {canReview ? (
          <select aria-label={t("qa.library.statusLabel")} className={SELECT} value={status}
            onChange={(e) => setStatus(e.target.value as CardStatus)}>
            {STATUSES.map((s) => (
              <option key={s} value={s}>{t(`qa.library.status.${s}`)}</option>
            ))}
          </select>
        ) : null}
        <Button type="submit" size="sm" variant="outline">{t("qa.library.searchButton")}</Button>
      </form>

      {lib.isLoading ? (
        <p className="mt-4 text-sm text-glitch-muted">{t("common.loading")}</p>
      ) : lib.isError ? (
        <ErrorState compact title={t("qa.library.loadFailed")} onRetry={() => void lib.refetch()} />
      ) : cards.length === 0 ? (
        <EmptyState compact icon={BookOpen} title={t("qa.library.empty")} />
      ) : (
        <ul className="mt-4 space-y-2">
          {cards.map((c) => (
            <KnowledgeCardItem key={`${c.id}:${c.version}`} card={c} canEdit={canReview} />
          ))}
        </ul>
      )}
      {lib.hasNextPage ? (
        <Button type="button" size="sm" variant="outline" className="mt-3" disabled={lib.isFetchingNextPage}
          onClick={() => void lib.fetchNextPage()}>
          {t("qa.library.loadMore")}
        </Button>
      ) : null}
    </section>
  );
}

function KnowledgeCardItem({ card, canEdit }: { card: KnowledgeCardWire; canEdit: boolean }) {
  const t = useT();
  const fmt = useFormat();
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [title, setTitle] = useState(card.title);
  const [answer, setAnswer] = useState(card.answer_md);
  const [tags, setTags] = useState(card.tags.join(", "));
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);

  async function patch(body: Parameters<typeof patchKnowledgeCard>[2]) {
    setBusy(true);
    setNotice(null);
    try {
      await patchKnowledgeCard(card.id, card.version, body);
      setEditing(false);
    } catch (e) {
      setNotice(e instanceof BffError && e.status === 412 ? t("qa.library.conflict") : t("qa.library.saveFailed"));
    } finally {
      setBusy(false);
      void queryClient.invalidateQueries({ queryKey: ["qa", "cards", card.community_id] });
    }
  }

  return (
    <li className="rounded-xl border border-glitch-border/70 p-3">
      {editing ? (
        <div className="space-y-2">
          <label className="block space-y-1 text-xs text-glitch-muted">
            <span>{t("qa.library.titleLabel")}</span>
            <Input value={title} maxLength={200} onChange={(e) => setTitle(e.target.value)} />
          </label>
          <label className="block space-y-1 text-xs text-glitch-muted">
            <span>{t("qa.library.answerLabel")}</span>
            <Textarea value={answer} maxLength={4000} rows={5} onChange={(e) => setAnswer(e.target.value)} />
          </label>
          <label className="block space-y-1 text-xs text-glitch-muted">
            <span>{t("qa.library.tagsLabel")}</span>
            <Input value={tags} onChange={(e) => setTags(e.target.value)} />
          </label>
          <div className="flex gap-2">
            <Button type="button" size="sm" disabled={busy || !title.trim() || !answer.trim()}
              onClick={() => void patch({ title: title.trim(), answer_md: answer.trim(), tags: parseTags(tags) })}>
              {t("qa.settings.save")}
            </Button>
            <Button type="button" size="sm" variant="ghost" disabled={busy} onClick={() => setEditing(false)}>
              {t("common.cancel")}
            </Button>
          </div>
        </div>
      ) : (
        <>
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <p className="font-medium text-glitch-text">{card.title}</p>
            <span className="text-[11px] text-glitch-muted">
              {t(`qa.library.status.${card.status}`)} · {t("qa.library.revision", { n: card.revision })} · {fmt.date(card.updated_at, { dateStyle: "medium" })}
            </span>
          </div>
          {card.question ? <p className="mt-1 text-xs text-glitch-muted">{card.question}</p> : null}
          <p className="mt-1.5 whitespace-pre-wrap break-words text-sm text-glitch-text">{card.answer_md}</p>
          <div className="mt-2 flex flex-wrap items-center gap-1.5 text-[11px] text-glitch-muted">
            {card.tags.map((tag) => (
              <span key={tag} className="rounded bg-glitch-surface px-1.5 py-0.5">#{tag}</span>
            ))}
            <span>{t("qa.library.sources", { count: card.source_message_ids.length })}</span>
          </div>
          {canEdit ? (
            <div className="mt-2 flex flex-wrap gap-1.5">
              <Button type="button" size="sm" variant="outline" className="h-7 text-xs" disabled={busy} onClick={() => setEditing(true)}>
                {t("qa.library.edit")}
              </Button>
              {card.status !== "PUBLISHED" ? (
                <Button type="button" size="sm" variant="outline" className="h-7 text-xs" disabled={busy}
                  onClick={() => void patch({ status: "PUBLISHED" })}>
                  {t("qa.library.publish")}
                </Button>
              ) : null}
              {card.status !== "ARCHIVED" ? (
                <Button type="button" size="sm" variant="ghost" className="h-7 text-xs" disabled={busy}
                  onClick={() => void patch({ status: "ARCHIVED" })}>
                  {t("qa.library.archive")}
                </Button>
              ) : null}
            </div>
          ) : null}
        </>
      )}
      {notice ? <p className="mt-2 text-xs text-glitch-muted" role="status">{notice}</p> : null}
    </li>
  );
}
