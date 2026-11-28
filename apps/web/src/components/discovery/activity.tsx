"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { useCallback, useEffect, useState, type ReactNode } from "react";
import { ArrowRight, Hash, Headphones, Megaphone, MessagesSquare, MonitorUp, Paperclip, Video } from "lucide-react";

import { CommunityArtwork, CommunityMark } from "@/components/discovery/artwork";
import { LiveDot } from "@/components/discovery/primitives";
import { UserAvatar } from "@/components/common/user-avatar";
import { useFormat, useT } from "@/i18n/provider";
import type { AnnouncementItem, ContinueItem, LiveRoom, MediaItem, PersonItem, ProfileLite, ThreadItem } from "@/lib/discovery/types";
import { messagingApi } from "@/lib/messaging/live-client";
import { cn } from "@/lib/utils";

const channelHref = (slug: string, channelId: string) => `/app/communities/${encodeURIComponent(slug)}/channels/${channelId}`;

/** "12 min" since a room's conversation started, refreshed each minute. */
function useSince(iso: string): string {
  const fmt = useFormat();
  const [, tick] = useState(0);
  useEffect(() => {
    const id = window.setInterval(() => tick((n) => n + 1), 60_000);
    return () => window.clearInterval(id);
  }, []);
  return fmt.relative(iso);
}

/** A live voice room: real counts from Media; join directly when you are a member. */
export function LiveRoomCard({ room, people }: { room: LiveRoom; people?: ReadonlyMap<string, PersonItem> }) {
  const t = useT();
  const fmt = useFormat();
  const since = useSince(room.activeSince);
  const friends = (room.friendIds ?? []).map((id) => people?.get(id)).filter((p): p is PersonItem => Boolean(p));
  const href = room.member ? channelHref(room.community.slug, room.channelId) : `/app/communities/${encodeURIComponent(room.community.slug)}`;
  return (
    <Link
      href={href}
      className="group relative isolate flex h-full min-h-44 flex-col justify-between overflow-hidden rounded-2xl p-4 ring-1 ring-glitch-border/70 transition hover:ring-glitch-danger/40 focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
    >
      <CommunityArtwork community={room.community} className="absolute inset-0 -z-10" scrim="full" />
      <div className="flex items-center justify-between gap-2">
        <span className="inline-flex items-center gap-1.5 rounded-full bg-glitch-danger/15 px-2 py-0.5 text-[11px] font-semibold tracking-wide text-glitch-danger uppercase">
          <LiveDot /> {t("discovery.live")}
        </span>
        <span className="text-[11px] text-glitch-muted">{since}</span>
      </div>
      <div className="mt-6 min-w-0">
        <p className="flex items-center gap-1.5 truncate font-display text-base font-semibold text-glitch-text">
          <Headphones className="size-4 shrink-0 text-glitch-muted" aria-hidden />
          <span className="truncate">{room.channelName}</span>
        </p>
        <p className="mt-0.5 flex items-center gap-1.5 truncate text-xs text-glitch-muted">
          <CommunityMark community={room.community} size="sm" className="size-5 rounded-md text-[8px]" />
          <span className="truncate">{room.community.name}</span>
        </p>
      </div>
      <div className="mt-4 flex items-center justify-between gap-2">
        <p className="flex items-center gap-3 text-xs text-glitch-text/90">
          <span>{t("discovery.inRoom", { count: room.participants, n: fmt.number(room.participants) })}</span>
          {room.cameras > 0 ? (
            <span className="inline-flex items-center gap-1" title={t("discovery.cameras", { n: room.cameras })}>
              <Video className="size-3.5" aria-hidden />
              <span className="sr-only">{t("discovery.cameras", { n: room.cameras })}</span>
              {room.cameras}
            </span>
          ) : null}
          {room.screens > 0 ? (
            <span className="inline-flex items-center gap-1" title={t("discovery.screens", { n: room.screens })}>
              <MonitorUp className="size-3.5" aria-hidden />
              <span className="sr-only">{t("discovery.screens", { n: room.screens })}</span>
              {room.screens}
            </span>
          ) : null}
        </p>
        {friends.length > 0 ? (
          <span className="flex -space-x-2" aria-label={t("discovery.friendsInRoom", { names: friends.map((f) => f.displayName).join(", ") })}>
            {friends.slice(0, 3).map((f) => (
              <UserAvatar key={f.userId} name={f.displayName} dicebearSeed={f.avatarSeed} size="xs" className="ring-2 ring-glitch-bg" />
            ))}
          </span>
        ) : (
          <span className="text-xs font-semibold text-glitch-accent">
            {room.full ? t("discovery.full") : room.member ? t("discovery.joinRoom") : t("discovery.viewCommunity")}
          </span>
        )}
      </div>
    </Link>
  );
}

/** Channels with unread messages you were reading before. */
export function ContinueList({ items }: { items: ContinueItem[] }) {
  const t = useT();
  const fmt = useFormat();
  return (
    <ul className="grid gap-2 sm:grid-cols-2">
      {items.map((c) => (
        <li key={c.channelId}>
          <Link
            href={channelHref(c.community.slug, c.channelId)}
            className="group flex items-center gap-3 rounded-2xl bg-glitch-surface p-3 ring-1 ring-glitch-border/60 transition hover:ring-glitch-accent/40 focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
          >
            <CommunityMark community={c.community} />
            <span className="min-w-0 flex-1">
              <span className="flex items-center gap-1 truncate text-sm font-semibold text-glitch-text">
                {c.channelType === "ANNOUNCEMENT" ? <Megaphone className="size-3.5 shrink-0 text-glitch-muted" aria-hidden /> : <Hash className="size-3.5 shrink-0 text-glitch-muted" aria-hidden />}
                <span className="truncate">{c.channelName}</span>
              </span>
              <span className="block truncate text-xs text-glitch-muted">
                {c.community.name}
                {c.lastActivityAt ? ` · ${fmt.relative(c.lastActivityAt)}` : ""}
              </span>
            </span>
            <span className="rounded-full bg-glitch-accent px-2 py-0.5 text-xs font-semibold text-glitch-bg tabular-nums" aria-label={t("discovery.unread", { count: c.unread, n: c.unread })}>
              {c.unread > 99 ? "99+" : c.unread}
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}

/** Friends, the ones in a room first. */
export function PeopleStrip({ people }: { people: PersonItem[] }) {
  const t = useT();
  return (
    <ul className="flex flex-wrap gap-2">
      {people.map((p) => (
        <li key={p.userId}>
          <Link
            href={p.inRoom ? channelHref(p.inRoom.communitySlug, p.inRoom.channelId) : `/app/u/${encodeURIComponent(p.handle)}`}
            className="flex items-center gap-2.5 rounded-full bg-glitch-surface py-1.5 pr-3.5 pl-1.5 ring-1 ring-glitch-border/60 transition hover:ring-glitch-accent/40 focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
          >
            <UserAvatar name={p.displayName} dicebearSeed={p.avatarSeed} size="sm" status={p.online === true ? "online" : p.online === false ? "offline" : undefined} />
            <span className="min-w-0">
              <span className="block max-w-36 truncate text-sm font-medium text-glitch-text">{p.displayName}</span>
              <span className="block max-w-40 truncate text-[11px] text-glitch-muted">
                {p.inRoom ? t("discovery.inVoice", { room: p.inRoom.channelName }) : p.online ? t("discovery.online") : `@${p.handle}`}
              </span>
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}

/** Public thread titles (Discover) or threads in your channels (Home). */
export function DiscussionList({ items, showCommunity = true }: { items: ThreadItem[]; showCommunity?: boolean }) {
  const t = useT();
  const fmt = useFormat();
  return (
    <ol className="divide-y divide-glitch-border/50 overflow-hidden rounded-2xl bg-glitch-surface ring-1 ring-glitch-border/60">
      {items.map((d) => (
        <li key={d.threadId}>
          <Link
            href={channelHref(d.community.slug, d.channelId)}
            className="group flex items-start gap-3 px-4 py-3 transition hover:bg-glitch-surface-2/60 focus-visible:bg-glitch-surface-2 focus-visible:outline-none"
          >
            <MessagesSquare className="mt-0.5 size-4 shrink-0 text-glitch-muted" aria-hidden />
            <span className="min-w-0 flex-1">
              <span className="line-clamp-2 text-sm font-medium text-glitch-text group-hover:text-glitch-accent">{d.name}</span>
              <span className="mt-0.5 block truncate text-xs text-glitch-muted">
                {showCommunity ? d.community.name : null}
                {showCommunity && d.channelName ? " · " : null}
                {d.channelName ? `#${d.channelName}` : null}
                {` · ${fmt.relative(d.lastActivityAt)}`}
              </span>
            </span>
            <span className="shrink-0 rounded-full bg-glitch-surface-2 px-2 py-0.5 text-[11px] text-glitch-muted tabular-nums">
              {t("discovery.replies", { count: d.replyCount, n: fmt.number(d.replyCount) })}
            </span>
          </Link>
        </li>
      ))}
    </ol>
  );
}

export function AnnouncementList({ items, profiles }: { items: AnnouncementItem[]; profiles: Record<string, ProfileLite> }) {
  const t = useT();
  const fmt = useFormat();
  return (
    <ul className="grid gap-3 md:grid-cols-2">
      {items.map((a) => {
        const author = profiles[a.authorId];
        return (
          <li key={a.messageId}>
            <Link
              href={channelHref(a.community.slug, a.channelId)}
              className="flex h-full flex-col rounded-2xl bg-glitch-surface p-4 ring-1 ring-glitch-border/60 transition hover:ring-glitch-accent/40 focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
            >
              <span className="flex items-center gap-2 text-xs text-glitch-muted">
                <CommunityMark community={a.community} size="sm" />
                <span className="min-w-0 flex-1 truncate">
                  <span className="font-medium text-glitch-text">{a.community.name}</span> · #{a.channelName}
                </span>
                <span className="shrink-0">{fmt.relative(a.createdAt)}</span>
              </span>
              <span className="mt-3 line-clamp-4 text-sm leading-relaxed text-glitch-text/90">
                {a.body || t("discovery.attachmentOnly")}
              </span>
              <span className="mt-auto flex items-center gap-2 pt-3 text-xs text-glitch-muted">
                {author ? <UserAvatar name={author.displayName} dicebearSeed={author.avatarSeed} size="xs" /> : null}
                {author ? author.displayName : null}
                {a.hasAttachments ? <Paperclip className="ml-auto size-3.5" aria-label={t("discovery.hasAttachments")} /> : null}
              </span>
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

function MediaTile({ m, big, profiles, onFail }: { m: MediaItem; big: boolean; profiles: Record<string, ProfileLite>; onFail: (id: string) => void }) {
  const t = useT();
  const url = useQuery({
    queryKey: ["messaging", "attachment-url", m.assetId],
    queryFn: () => messagingApi.attachmentUrl(m.assetId),
    staleTime: 4 * 60 * 1000,
    gcTime: 4 * 60 * 1000,
  });
  const author = profiles[m.authorId]?.displayName;
  useEffect(() => {
    if (url.isError) onFail(m.assetId);
  }, [url.isError, m.assetId, onFail]);
  return (
    <Link
      href={channelHref(m.community.slug, m.channelId)}
      className={cn(
        "group relative block overflow-hidden rounded-2xl bg-glitch-surface ring-1 ring-glitch-border/60 focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none",
        big ? "col-span-2 row-span-2" : "",
      )}
      aria-label={t("discovery.imageIn", { channel: m.channelName, community: m.community.name })}
    >
      {url.data ? (
        // eslint-disable-next-line @next/next/no-img-element -- presigned, short-lived URL
        <img
          src={url.data.url}
          alt=""
          className="size-full object-cover transition duration-500 motion-safe:group-hover:scale-[1.03]"
          loading="lazy"
          decoding="async"
          onError={() => onFail(m.assetId)}
        />
      ) : (
        <span className="block size-full animate-pulse bg-glitch-surface-2 motion-reduce:animate-none" aria-hidden />
      )}
      <span className="pointer-events-none absolute inset-x-0 bottom-0 bg-linear-to-t from-black/75 to-transparent px-3 pt-8 pb-2 text-[11px] text-white/90 opacity-100 transition sm:opacity-0 sm:group-hover:opacity-100 sm:group-focus-visible:opacity-100">
        <span className="block truncate font-medium">{m.community.name} · #{m.channelName}</span>
        {author ? <span className="block truncate text-white/70">{author}</span> : null}
      </span>
    </Link>
  );
}

/**
 * Bento grid of recent images from channels you can read. Images whose file
 * is gone are dropped; below 3 images the whole section (header included)
 * is hidden rather than showing holes.
 */
export function MediaGallery({ items, profiles, header }: { items: MediaItem[]; profiles: Record<string, ProfileLite>; header?: ReactNode }) {
  const [failed, setFailed] = useState<ReadonlySet<string>>(() => new Set());
  const onFail = useCallback((id: string) => setFailed((s) => (s.has(id) ? s : new Set(s).add(id))), []);
  const shown = items.filter((m) => !failed.has(m.assetId));
  if (shown.length < 3) return null;
  return (
    <>
      {header}
      <div className="grid auto-rows-[9rem] grid-cols-2 gap-2 sm:auto-rows-[10rem] sm:grid-cols-4 lg:grid-cols-6">
        {shown.map((m, i) => (
          <MediaTile key={m.assetId} m={m} big={i === 0 || i === 5} profiles={profiles} onFail={onFail} />
        ))}
      </div>
    </>
  );
}

export function SeeAllLink({ href, label }: { href: string; label: string }) {
  return (
    <Link href={href} className="inline-flex items-center gap-1 text-sm font-medium text-glitch-accent hover:underline">
      {label} <ArrowRight className="size-3.5" aria-hidden />
    </Link>
  );
}
