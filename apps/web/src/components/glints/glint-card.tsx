"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import {
  Bookmark,
  BookmarkCheck,
  EyeOff,
  Hash,
  Layers,
  Link2,
  Loader2,
  MessageCircle,
  MoreHorizontal,
  Pin,
  PinOff,
  Sparkles,
  Star,
  Trash2,
  TriangleAlert,
} from "lucide-react";
import { toast } from "sonner";

import { UserAvatar } from "@/components/common/user-avatar";
import {
  AddToCollectionDialog,
  DropIn,
  RelayButton,
  RelayRef,
  SignalBadge,
} from "@/components/glints/glint-extras";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { useShell } from "@/hooks/bff/use-shell";
import {
  useBookmark,
  useDeleteGlint,
  useHideGlint,
  usePlace,
  useReact,
  useVote,
  type PlaceSurface,
} from "@/hooks/glints/use-glints";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import {
  REACTION_EMOJI,
  REACTION_KEYS,
  type Glint,
  type GlintMedia,
  type GlintRefs,
  type ReactionKey,
} from "@/lib/glints/types";
import { cn } from "@/lib/utils";

/** What the surface lets the viewer manage (Community decides; this only shows the menu items). */
export type CardManage = {
  /** The community or channel surface this card is shown on, if the viewer may pin there. */
  surface?: PlaceSurface;
  /** True when the viewer holds MANAGE_GLINTS where the Glint comes from (remove). */
  canRemove?: boolean;
};

function useRefs(refs: GlintRefs, g: Glint) {
  const author = refs.profiles[g.author_user_id];
  const community = g.community_id
    ? refs.communities[g.community_id]
    : undefined;
  const channel = g.channel_id ? refs.channels[g.channel_id] : undefined;
  return { author, community, channel };
}

/** Plays only while on screen; never autoplays sound. */
export function GlintVideo({
  media,
  active = true,
  muted = true,
  className,
}: {
  media: GlintMedia;
  active?: boolean;
  muted?: boolean;
  className?: string;
}) {
  const ref = useRef<HTMLVideoElement>(null);
  const src = media.urls["720p"] ?? media.urls["360p"];
  useEffect(() => {
    const v = ref.current;
    if (!v) return;
    const io = new IntersectionObserver(
      ([e]) => {
        if (
          e.isIntersecting &&
          e.intersectionRatio > 0.6 &&
          active &&
          !document.hidden
        )
          void v.play().catch(() => undefined);
        else v.pause();
      },
      { threshold: [0, 0.6, 1] },
    );
    io.observe(v);
    const onVis = () => document.hidden && v.pause();
    document.addEventListener("visibilitychange", onVis);
    return () => {
      io.disconnect();
      document.removeEventListener("visibilitychange", onVis);
    };
  }, [active]);
  if (!src) return null;
  return (
    <video
      ref={ref}
      className={cn("h-full w-full bg-black object-contain", className)}
      src={src}
      poster={media.poster_url || undefined}
      muted={muted}
      loop
      playsInline
      controls
      preload="metadata"
    />
  );
}

function MediaBlock({
  g,
  mutedVideo = true,
  active = true,
  tall = false,
}: {
  g: Glint;
  mutedVideo?: boolean;
  active?: boolean;
  tall?: boolean;
}) {
  const t = useT();
  const [i, setI] = useState(0);
  const media = g.media;
  if (media.length === 0) return null;
  const notReady = media.some((m) => m.state !== "READY");
  if (notReady) {
    const failed = media.some(
      (m) => m.state === "FAILED" || m.state === "REJECTED",
    );
    return (
      <div className="flex aspect-video items-center justify-center gap-2 rounded-xl bg-glitch-surface-2 text-sm text-glitch-muted">
        {failed ? (
          <TriangleAlert className="size-4 text-glitch-danger" aria-hidden />
        ) : (
          <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden />
        )}
        {failed
          ? t("glints.card.failedProcessing")
          : t("glints.card.processing")}
      </div>
    );
  }
  const box = tall ? "max-h-[70svh]" : "max-h-[520px]";
  if (g.format === "VIDEO") {
    return (
      <div
        className={cn(
          "overflow-hidden rounded-xl bg-black",
          tall ? "h-[70svh]" : "aspect-video",
        )}
      >
        <GlintVideo media={media[0]} muted={mutedVideo} active={active} />
      </div>
    );
  }
  if (g.format === "AUDIO") {
    const track = media.find((m) => m.kind === "AUDIO");
    const cover = media.find((m) => m.kind === "IMAGE");
    return (
      <div className="flex items-center gap-3 rounded-xl bg-glitch-surface-2 p-3">
        {cover?.urls.thumb ? (
          // eslint-disable-next-line @next/next/no-img-element -- signed, short-lived URL
          <img
            src={cover.urls.thumb}
            alt={cover.alt_text ?? t("glints.card.audioCover")}
            className="size-16 rounded-lg object-cover"
          />
        ) : null}
        {track?.urls.aac ? (
          <audio
            controls
            preload="none"
            src={track.urls.aac}
            className="w-full"
          />
        ) : null}
      </div>
    );
  }
  const m = media[Math.min(i, media.length - 1)];
  const src = m.urls.display ?? m.urls.thumb;
  return (
    <div className="relative overflow-hidden rounded-xl bg-glitch-surface-2">
      {/* eslint-disable-next-line @next/next/no-img-element -- signed, short-lived URL */}
      <img
        src={src}
        alt={m.alt_text ?? ""}
        className={cn("mx-auto w-full object-contain", box)}
        loading="lazy"
      />
      {media.length > 1 ? (
        <div
          className="absolute inset-x-0 bottom-2 flex justify-center gap-1.5"
          role="group"
          aria-label={t("glints.card.media", { n: i + 1, total: media.length })}
        >
          {media.map((x, idx) => (
            <button
              key={x.asset_id}
              type="button"
              aria-label={t("glints.card.media", {
                n: idx + 1,
                total: media.length,
              })}
              aria-current={idx === i}
              onClick={() => setI(idx)}
              className={cn(
                "size-2 rounded-full ring-1 ring-black/30",
                idx === i ? "bg-white" : "bg-white/50",
              )}
            />
          ))}
        </div>
      ) : null}
    </div>
  );
}

function Poll({ g }: { g: Glint }) {
  const t = useT();
  const vote = useVote();
  const total = g.poll.reduce((s, o) => s + o.votes, 0);
  const voted = g.my_vote !== null;
  return (
    <ul className="space-y-1.5">
      {g.poll.map((o) => {
        const pct = total ? Math.round((o.votes / total) * 100) : 0;
        const mine = g.my_vote === o.position;
        return (
          <li key={o.position}>
            <button
              type="button"
              disabled={voted || vote.isPending || g.state !== "PUBLISHED"}
              onClick={() => vote.mutate({ id: g.id, position: o.position })}
              aria-label={t("glints.card.voteFor", { option: o.label })}
              className={cn(
                "relative flex w-full items-center justify-between overflow-hidden rounded-lg border px-3 py-2 text-left text-sm",
                mine
                  ? "border-glitch-accent text-glitch-text"
                  : "border-glitch-border text-glitch-text hover:border-glitch-accent/60",
                voted && "cursor-default",
              )}
            >
              {voted ? (
                <span
                  aria-hidden
                  className="absolute inset-y-0 left-0 bg-glitch-accent/15"
                  style={{ width: `${pct}%` }}
                />
              ) : null}
              <span className="relative">{o.label}</span>
              {voted ? (
                <span className="relative text-xs text-glitch-muted">
                  {pct}%
                </span>
              ) : null}
            </button>
          </li>
        );
      })}
      <li className="text-xs text-glitch-muted">
        {t("glints.card.votes", { count: total })}
      </li>
    </ul>
  );
}

export function ReactionBar({
  g,
  onComments,
  compact = false,
}: {
  g: Glint;
  onComments?: () => void;
  compact?: boolean;
}) {
  const t = useT();
  const fmt = useFormat();
  const react = useReact();
  const bookmark = useBookmark();
  const live = g.state === "PUBLISHED";
  return (
    <div
      className={cn(
        "flex items-center gap-1",
        compact ? "flex-col" : "flex-wrap",
      )}
    >
      <Popover>
        <PopoverTrigger
          render={
            <Button
              variant="ghost"
              size="sm"
              disabled={!live}
              aria-label={t("glints.card.react")}
            >
              <span aria-hidden>
                {g.my_reactions.length
                  ? REACTION_EMOJI[g.my_reactions[0]]
                  : "🤍"}
              </span>
              <span className="tabular-nums">
                {fmt.number(g.reaction_count)}
              </span>
            </Button>
          }
        />
        <PopoverContent className="flex w-auto gap-1 p-1.5" side="top">
          {REACTION_KEYS.map((k: ReactionKey) => {
            const on = g.my_reactions.includes(k);
            return (
              <button
                key={k}
                type="button"
                aria-pressed={on}
                aria-label={
                  on
                    ? t("glints.card.reacted", { reaction: k })
                    : t("glints.card.reactWith", { reaction: k })
                }
                onClick={() => react.mutate({ id: g.id, key: k, on: !on })}
                className={cn(
                  "grid size-9 place-items-center rounded-lg text-lg hover:bg-glitch-surface-2",
                  on && "bg-glitch-accent/15 ring-1 ring-glitch-accent/40",
                )}
              >
                {REACTION_EMOJI[k]}
              </button>
            );
          })}
        </PopoverContent>
      </Popover>
      {onComments ? (
        <Button
          variant="ghost"
          size="sm"
          onClick={onComments}
          aria-label={t("glints.card.comments", { count: g.comment_count })}
        >
          <MessageCircle aria-hidden />
          <span className="tabular-nums">{fmt.number(g.comment_count)}</span>
        </Button>
      ) : null}
      <Button
        variant="ghost"
        size="icon-sm"
        disabled={!live}
        aria-pressed={g.bookmarked}
        aria-label={
          g.bookmarked ? t("glints.card.unbookmark") : t("glints.card.bookmark")
        }
        onClick={() => bookmark.mutate({ id: g.id, on: !g.bookmarked })}
      >
        {g.bookmarked ? (
          <BookmarkCheck className="text-glitch-accent" aria-hidden />
        ) : (
          <Bookmark aria-hidden />
        )}
      </Button>
    </div>
  );
}

function CardMenu({
  g,
  refs,
  manage,
}: {
  g: Glint;
  refs: GlintRefs;
  manage?: CardManage;
}) {
  const t = useT();
  const me = useShell().data?.me;
  const del = useDeleteGlint();
  const [collect, setCollect] = useState(false);
  const hide = useHideGlint();
  const place = usePlace();
  const mine = me?.id === g.author_user_id;
  const authorName =
    refs.profiles[g.author_user_id]?.displayName ??
    t("glints.card.unknownAuthor");
  const onErr = (err: unknown) =>
    toast.error(
      err instanceof BffError && err.code === "limit_reached"
        ? t("glints.card.limit")
        : t("glints.card.error"),
    );
  const placed = Boolean(g.placement);
  const s = manage?.surface;
  const canPlace =
    g.state === "PUBLISHED" &&
    ((s?.kind === "community" && g.community_id === s.id) ||
      (s?.kind === "channel" && g.channel_id === s.id) ||
      (mine && g.origin_type === "PERSONAL"));
  const surface: PlaceSurface | undefined =
    s && s.kind !== "profile"
      ? s
      : mine && g.origin_type === "PERSONAL" && me
        ? { kind: "profile", id: me.id }
        : undefined;
  const placeLabel = !surface
    ? ""
    : surface.kind === "community"
      ? placed
        ? t("glints.card.unfeature")
        : t("glints.card.feature")
      : surface.kind === "channel"
        ? placed
          ? t("glints.card.unpinChannel")
          : t("glints.card.pinChannel")
        : placed
          ? t("glints.card.unpinProfile")
          : t("glints.card.pinProfile");
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t("glints.card.more")}
            >
              <MoreHorizontal aria-hidden />
            </Button>
          }
        />
        <DropdownMenuContent align="end" className="min-w-56">
          <DropdownMenuGroup>
            <DropdownMenuItem
              onClick={() => {
                void navigator.clipboard?.writeText(
                  `${window.location.origin}/app/glints/${g.id}`,
                );
                toast.success(t("glints.card.linkCopied"));
              }}
            >
              <Link2 aria-hidden /> {t("glints.card.copyLink")}
            </DropdownMenuItem>
            {mine && g.state === "PUBLISHED" ? (
              <DropdownMenuItem onClick={() => setCollect(true)}>
                <Layers aria-hidden /> {t("glints.collections.addTo")}
              </DropdownMenuItem>
            ) : null}
            {canPlace && surface ? (
              <DropdownMenuItem
                onClick={() =>
                  place.mutate(
                    { surface, glintId: g.id, on: !placed },
                    {
                      onSuccess: () => toast.success(t("glints.card.placed")),
                      onError: onErr,
                    },
                  )
                }
              >
                {placed ? <PinOff aria-hidden /> : <Pin aria-hidden />}{" "}
                {placeLabel}
              </DropdownMenuItem>
            ) : null}
          </DropdownMenuGroup>
          {!mine ? (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuGroup>
                <DropdownMenuItem
                  onClick={() =>
                    hide.mutate(
                      { id: g.id, author: false },
                      { onSuccess: () => toast(t("glints.card.hidden")) },
                    )
                  }
                >
                  <EyeOff aria-hidden /> {t("glints.card.notInterested")}
                </DropdownMenuItem>
                <DropdownMenuItem
                  onClick={() =>
                    hide.mutate(
                      { id: g.id, author: true },
                      { onSuccess: () => toast(t("glints.card.hidden")) },
                    )
                  }
                >
                  <EyeOff aria-hidden />{" "}
                  {t("glints.card.hideAuthor", { name: authorName })}
                </DropdownMenuItem>
              </DropdownMenuGroup>
            </>
          ) : null}
          {mine || (manage?.canRemove && g.origin_type !== "PERSONAL") ? (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem
                variant="destructive"
                onClick={() =>
                  del.mutate(g.id, {
                    onSuccess: () =>
                      toast.success(
                        mine
                          ? t("glints.card.deleted")
                          : t("glints.card.removed"),
                      ),
                    onError: onErr,
                  })
                }
              >
                <Trash2 aria-hidden />{" "}
                {mine ? t("glints.card.delete") : t("glints.card.remove")}
              </DropdownMenuItem>
            </>
          ) : null}
        </DropdownMenuContent>
      </DropdownMenu>
      {collect ? (
        <AddToCollectionDialog
          glintId={g.id}
          open={collect}
          onOpenChange={setCollect}
        />
      ) : null}
    </>
  );
}

export function GlintHeader({
  g,
  refs,
  manage,
}: {
  g: Glint;
  refs: GlintRefs;
  manage?: CardManage;
}) {
  const t = useT();
  const fmt = useFormat();
  const { author, community, channel } = useRefs(refs, g);
  const name = author?.displayName ?? t("glints.card.unknownAuthor");
  const when = g.published_at ?? g.updated_at;
  return (
    <header className="flex items-start gap-3">
      <UserAvatar
        name={name}
        dicebearSeed={author?.avatarSeed ?? null}
        size="md"
      />
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-x-1.5 text-sm">
          {author ? (
            <Link
              href={`/app/u/${author.handle}`}
              className="font-semibold text-glitch-text hover:underline"
            >
              {name}
            </Link>
          ) : (
            <span className="font-semibold text-glitch-text">{name}</span>
          )}
          <time dateTime={when} className="text-xs text-glitch-muted">
            {fmt.relative(when)}
          </time>
          {g.audience !== "PUBLIC" ? (
            <span className="rounded-full bg-glitch-surface-2 px-2 py-0.5 text-[11px] text-glitch-muted">
              {t(`glints.audience.${g.audience}`)}
            </span>
          ) : null}
        </div>
        <div className="flex flex-wrap items-center gap-x-2 text-xs text-glitch-muted">
          {g.origin_type === "CHANNEL" && community ? (
            <Link
              href={`/app/communities/${community.slug}/channels/${g.channel_id}?tab=glints`}
              className="inline-flex items-center gap-0.5 hover:text-glitch-text"
            >
              <Hash className="size-3" aria-hidden />
              {t("glints.card.fromChannel", { channel: channel?.name ?? "…" })}
            </Link>
          ) : null}
          {community ? (
            <Link
              href={`/app/communities/${community.slug}/glints`}
              className="hover:text-glitch-text"
            >
              {t("glints.card.inCommunity", { community: community.name })}
            </Link>
          ) : null}
          {g.placement ? (
            <span className="inline-flex items-center gap-0.5 text-glitch-accent">
              {g.placement.surface_type === "COMMUNITY_FEATURED" ? (
                <Star className="size-3" aria-hidden />
              ) : (
                <Pin className="size-3" aria-hidden />
              )}
              {g.placement.surface_type === "COMMUNITY_FEATURED"
                ? t("glints.card.featured")
                : t("glints.card.pinned")}
            </span>
          ) : null}
          {g.state === "DRAFT" ? <span>{t("glints.card.draft")}</span> : null}
          <SignalBadge g={g} />
        </div>
      </div>
      <CardMenu g={g} refs={refs} manage={manage} />
    </header>
  );
}

export function GlintBody({
  g,
  refs,
  active = true,
  mutedVideo = true,
  tall = false,
}: {
  g: Glint;
  refs?: GlintRefs;
  active?: boolean;
  mutedVideo?: boolean;
  tall?: boolean;
}) {
  return (
    <div className="space-y-3">
      {g.title ? (
        <h3 className="font-display text-base font-semibold text-glitch-text">
          {g.title}
        </h3>
      ) : null}
      {g.caption ? (
        <p className="whitespace-pre-wrap break-words text-sm text-glitch-text">
          {g.caption}
        </p>
      ) : null}
      {refs ? (
        <RelayRef
          g={g}
          refs={refs}
          renderMedia={(p) => (
            <MediaBlock g={p} active={active} mutedVideo={mutedVideo} />
          )}
        />
      ) : null}
      <MediaBlock g={g} active={active} mutedVideo={mutedVideo} tall={tall} />
      {g.format === "POLL" ? <Poll g={g} /> : null}
      {g.topics.length ? (
        <ul className="flex flex-wrap gap-1.5">
          {g.topics.map((tp) => (
            <li
              key={tp}
              className="inline-flex items-center gap-0.5 rounded-full bg-glitch-accent/10 px-2 py-0.5 text-xs text-glitch-accent"
            >
              <Sparkles className="size-3" aria-hidden />
              {tp}
            </li>
          ))}
        </ul>
      ) : null}
      {refs ? <DropIn g={g} refs={refs} /> : null}
    </div>
  );
}

export function GlintCard({
  g,
  refs,
  manage,
  onComments,
}: {
  g: Glint;
  refs: GlintRefs;
  manage?: CardManage;
  onComments: (g: Glint) => void;
}) {
  return (
    <article
      aria-labelledby={`glint-${g.id}-author`}
      className={cn(
        "space-y-3 rounded-2xl border bg-glitch-surface p-4",
        g.placement ? "border-glitch-accent/40" : "border-glitch-border",
      )}
    >
      <span id={`glint-${g.id}-author`} className="sr-only">
        {refs.profiles[g.author_user_id]?.displayName ?? ""}
      </span>
      <GlintHeader g={g} refs={refs} manage={manage} />
      <GlintBody g={g} refs={refs} />
      <div className="flex flex-wrap items-center gap-1">
        <ReactionBar g={g} onComments={() => onComments(g)} />
        <RelayButton g={g} refs={refs} />
      </div>
    </article>
  );
}
