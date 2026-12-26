/**
 * Builds the Home payload (GL-ADR-033) from upstream parts. Pure: the route
 * fetches, this decides what is shown. A failed part only removes its own
 * sections and is listed in `degraded`; empty sections are omitted.
 */

import { avatarRef } from "../profile/avatar-ref.ts";
import { excludeJoined, section, toCard, toDiscussions, toLiveRooms, uniqueCards, type CardWire, type DiscussionWire, type OccupancyWire } from "./shape.ts";
import type {
  AnnouncementItem, CommunityCard, ContinueItem, HomePayload, MediaItem, PersonItem, ProfileLite, ThreadItem, YourCommunity,
} from "./types.ts";

export type PartLike<T> = { ok: true; data: T } | { ok: false; status: number; code: string };

export type HomeChannelWire = { id: string; name: string; channel_type: string; state?: string; user_limit?: number | null; nsfw?: boolean };
export type HomeIndexWire = { items: (CardWire & { channels?: HomeChannelWire[] })[] };
export type ReadStateWire = { items: { channel_id: string; last_seq: number; last_read_seq: number; unread: number; last_activity_at: string | null }[] };
export type FeedWire = {
  latest?: { id: string; channel_id: string; author_id: string; body: string; attachments?: number; created_at: string }[];
  media?: { asset_id: string; message_id: string; channel_id: string; author_id: string; width: number; height: number; created_at: string }[];
  threads?: { id: string; channel_id: string; created_by: string; name: string; reply_count: number; updated_at: string }[];
};
export type FriendWire = { items: { user: { id: string; handle: string; display_name?: string; avatar_kind?: string; avatar_seed?: string | null; avatar_object_key?: string | null } }[] };
export type RosterWire = { items: { channel_id: string; participants: { user_id: string }[] }[] };
export type PresenceWire = { items: { user_id: string; online: boolean | null }[] };

export type HomeParts = {
  interests: PartLike<{ topic_keys?: string[] }>;
  index: PartLike<HomeIndexWire>;
  friends: PartLike<FriendWire>;
  blocked: ReadonlySet<string>;
  readStates?: PartLike<ReadStateWire>;
  announcements?: PartLike<FeedWire>;
  feed?: PartLike<FeedWire>;
  occupancy?: PartLike<{ items: OccupancyWire[] }>;
  rosters?: PartLike<RosterWire>;
  presence?: PartLike<PresenceWire>;
  recommended?: PartLike<{ items: CardWire[] }>;
  spotlight?: PartLike<{ items: CardWire[] }>;
  trending?: PartLike<{ items: DiscussionWire[] }>;
  profiles: Record<string, ProfileLite>;
};

const MAX_BODY = 280;

function clip(s: string): string {
  const t = s.replace(/\s+/g, " ").trim();
  return t.length > MAX_BODY ? `${t.slice(0, MAX_BODY - 1)}…` : t;
}

/** Channel lists by kind from the home index (members only see what they may view). */
export function homeChannels(index: HomeIndexWire) {
  const byId = new Map<string, { channel: HomeChannelWire; community: CommunityCard }>();
  const text: string[] = [];
  const announcement: string[] = [];
  const voice: string[] = [];
  for (const c of index.items ?? []) {
    const card = toCard(c);
    for (const ch of c.channels ?? []) {
      if (ch.state && ch.state !== "ACTIVE") continue;
      byId.set(ch.id, { channel: ch, community: card });
      if (ch.channel_type === "VOICE") voice.push(ch.id);
      else if (ch.channel_type === "ANNOUNCEMENT") announcement.push(ch.id);
      else if (!ch.nsfw) text.push(ch.id);
    }
  }
  return { byId, text, announcement, voice };
}

export function buildHome(p: HomeParts): HomePayload {
  const degraded: string[] = [];
  const note = (name: string, part: PartLike<unknown> | undefined) => {
    if (part && !part.ok) degraded.push(name);
  };
  note("interests", p.interests);
  note("communities", p.index);
  note("friends", p.friends);
  note("continue", p.readStates);
  note("announcements", p.announcements);
  note("highlights", p.feed);
  note("live", p.occupancy);
  note("people", p.presence);
  note("recommended", p.recommended);
  note("spotlight", p.spotlight);
  note("trending", p.trending);

  const interests = p.interests.ok ? p.interests.data.topic_keys ?? [] : [];
  const index: HomeIndexWire = p.index.ok ? p.index.data : { items: [] };
  const { byId } = homeChannels(index);
  const cards = new Map(index.items.map((c) => [c.id, toCard(c)]));
  const joined = new Set(cards.keys());
  const blocked = p.blocked;

  // Live rooms in my communities, with the friends inside.
  const friendIds = new Set(p.friends.ok ? p.friends.data.items.map((f) => f.user.id) : []);
  const rosterByChannel = new Map<string, string[]>();
  if (p.rosters?.ok) for (const r of p.rosters.data.items) rosterByChannel.set(r.channel_id, r.participants.map((x) => x.user_id));
  const names = new Map([...byId].map(([id, v]) => [id, v.channel.name]));
  const live = p.occupancy?.ok
    ? toLiveRooms(p.occupancy.data.items, cards, names, () => true).map((r) => {
        const f = (rosterByChannel.get(r.channelId) ?? []).filter((u) => friendIds.has(u) && !blocked.has(u));
        return f.length > 0 ? { ...r, friendIds: f } : r;
      })
    : [];
  live.sort((a, b) => (b.friendIds?.length ?? 0) - (a.friendIds?.length ?? 0) || b.participants - a.participants);

  // Unread per channel → Continue + per-community badge.
  const unreadByCommunity = new Map<string, number>();
  const cont: ContinueItem[] = [];
  if (p.readStates?.ok) {
    for (const rs of p.readStates.data.items) {
      const hit = byId.get(rs.channel_id);
      if (!hit) continue;
      unreadByCommunity.set(hit.community.id, (unreadByCommunity.get(hit.community.id) ?? 0) + rs.unread);
      if (rs.unread > 0 && rs.last_read_seq > 0 && hit.channel.channel_type !== "VOICE") {
        cont.push({
          community: hit.community, channelId: rs.channel_id, channelName: hit.channel.name,
          channelType: hit.channel.channel_type, unread: rs.unread, lastActivityAt: rs.last_activity_at,
        });
      }
    }
  }
  cont.sort((a, b) => (b.lastActivityAt ?? "").localeCompare(a.lastActivityAt ?? ""));

  const liveByCommunity = new Map<string, number>();
  for (const r of live) liveByCommunity.set(r.community.id, (liveByCommunity.get(r.community.id) ?? 0) + 1);
  const communities: YourCommunity[] = [...cards.values()]
    .map((c) => ({ ...c, unread: unreadByCommunity.get(c.id) ?? 0, liveRooms: liveByCommunity.get(c.id) ?? 0 }))
    .sort((a, b) => b.liveRooms - a.liveRooms || b.unread - a.unread || a.name.localeCompare(b.name));

  // People: accepted friends, online first, with the room they are in.
  const online = new Map<string, boolean | null>();
  if (p.presence?.ok) for (const x of p.presence.data.items) online.set(x.user_id, x.online);
  const roomOf = new Map<string, PersonItem["inRoom"]>();
  for (const r of live) {
    for (const u of r.friendIds ?? []) {
      roomOf.set(u, { channelId: r.channelId, channelName: r.channelName, communitySlug: r.community.slug, communityName: r.community.name });
    }
  }
  const people: PersonItem[] = p.friends.ok
    ? p.friends.data.items
        .filter((f) => !blocked.has(f.user.id))
        .map((f) => ({
          userId: f.user.id, displayName: f.user.display_name || f.user.handle, handle: f.user.handle,
          avatarSeed: avatarRef(f.user), online: online.get(f.user.id) ?? null, inRoom: roomOf.get(f.user.id),
        }))
        .sort((a, b) => Number(Boolean(b.inRoom)) - Number(Boolean(a.inRoom)) || Number(b.online === true) - Number(a.online === true))
        .slice(0, 16)
    : [];

  // Announcements (latest per announcement channel).
  const announcements: AnnouncementItem[] = [];
  if (p.announcements?.ok) {
    for (const m of p.announcements.data.latest ?? []) {
      const hit = byId.get(m.channel_id);
      if (!hit || blocked.has(m.author_id) || (!m.body.trim() && !m.attachments)) continue;
      announcements.push({
        messageId: m.id, body: clip(m.body), createdAt: m.created_at, authorId: m.author_id,
        channelId: m.channel_id, channelName: hit.channel.name, community: hit.community, hasAttachments: (m.attachments ?? 0) > 0,
      });
    }
    announcements.sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  }

  // Highlights (images) and discussions (threads) in my channels.
  const highlights: MediaItem[] = [];
  const discussions: ThreadItem[] = [];
  if (p.feed?.ok) {
    const seenAuthor = new Map<string, number>();
    for (const m of p.feed.data.media ?? []) {
      const hit = byId.get(m.channel_id);
      if (!hit || blocked.has(m.author_id) || m.width <= 0 || m.height <= 0) continue;
      // At most 2 images per author so one poster cannot fill the gallery.
      const n = seenAuthor.get(m.author_id) ?? 0;
      if (n >= 2) continue;
      seenAuthor.set(m.author_id, n + 1);
      highlights.push({
        assetId: m.asset_id, messageId: m.message_id, channelId: m.channel_id, channelName: hit.channel.name,
        community: hit.community, width: m.width, height: m.height, createdAt: m.created_at, authorId: m.author_id,
      });
    }
    highlights.sort((a, b) => b.createdAt.localeCompare(a.createdAt));
    for (const t of p.feed.data.threads ?? []) {
      const hit = byId.get(t.channel_id);
      if (!hit || blocked.has(t.created_by) || !t.name.trim()) continue;
      discussions.push({
        threadId: t.id, name: t.name, replyCount: t.reply_count, lastActivityAt: t.updated_at, channelId: t.channel_id,
        channelName: hit.channel.name,
        community: { id: hit.community.id, slug: hit.community.slug, name: hit.community.name, topicKeys: hit.community.topicKeys },
      });
    }
    discussions.sort((a, b) => b.lastActivityAt.localeCompare(a.lastActivityAt) || b.replyCount - a.replyCount);
  }

  const recommendedAll = p.recommended?.ok ? p.recommended.data.items.map(toCard) : [];
  const spotlightAll = p.spotlight?.ok ? p.spotlight.data.items.map(toCard) : [];
  const spotlight = excludeJoined(
    uniqueCards(spotlightAll.filter((c) => c.bannerUrl), spotlightAll),
    joined,
    5,
  );
  const spotIds = new Set(spotlight.map((c) => c.id));
  const recommended = excludeJoined(recommendedAll.filter((c) => !spotIds.has(c.id)), joined, 12);
  const trending = p.trending?.ok ? toDiscussions(p.trending.data.items, blocked).filter((d) => !joined.has(d.community.id)).slice(0, 8) : [];

  return {
    interests,
    spotlight: section(spotlight),
    live: section(live.slice(0, 12)),
    continue: section(cont.slice(0, 8)),
    people: section(people),
    highlights: section(highlights.slice(0, 12), 3),
    discussions: section(discussions.slice(0, 8)),
    announcements: section(announcements.slice(0, 6)),
    communities: section(communities),
    trending: section(trending),
    recommended: section(recommended),
    profiles: p.profiles,
    degraded,
  };
}

/** User ids whose names the Home page shows (authors and friends in rooms). */
export function homeProfileIds(p: Pick<HomeParts, "announcements" | "feed">): string[] {
  const ids = new Set<string>();
  if (p.announcements?.ok) for (const m of p.announcements.data.latest ?? []) ids.add(m.author_id);
  if (p.feed?.ok) for (const m of p.feed.data.media ?? []) ids.add(m.author_id);
  return [...ids].slice(0, 200);
}
