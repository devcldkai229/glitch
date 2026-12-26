/** Broadcast Control wire types (GL-ADR-040), as /api/bff/live and /api/gw/broadcast return them. */

import type { ProfileRef } from "@/lib/community/mappers";

export type LiveState = "DRAFT" | "STARTING" | "LIVE" | "RECONNECTING" | "ENDING" | "ENDED" | "FAILED" | "CANCELLED";
export type LiveOrigin = "PERSONAL" | "COMMUNITY" | "CHANNEL";
export type LiveAudience = "PUBLIC" | "FOLLOWERS" | "FRIENDS" | "MEMBERS" | "CHANNEL";

export type Broadcast = {
  id: string;
  host_user_id: string;
  origin_type: LiveOrigin;
  community_id: string | null;
  channel_id: string | null;
  title: string;
  orientation: "LANDSCAPE" | "PORTRAIT";
  audience: LiveAudience;
  discoverable: boolean;
  gifts_enabled: boolean;
  chat_mode: string;
  slow_mode_seconds: number;
  state: LiveState;
  generation: number;
  started_at: string | null;
  live_at: string | null;
  ended_at: string | null;
  end_reason: string | null;
  peak_viewers: number;
  /** Taxonomy key (gaming, gaming.rpg…), GL-ADR-044. */
  topic_key?: string | null;
  /** When the discovery thumbnail was taken (null: none yet). */
  thumbnail_at?: string | null;
  /** Cohosts on the stage now (a count; multi-host lives). */
  cohosts?: number;
  /** Invite-a-friend shares (copy link / share sheet). */
  share_count: number;
  created_at: string;
  version: number;
  role: "HOST" | "COHOST" | "INVITED" | "";
  viewers: number;
  roles?: { user_id: string; role: string; state: string }[];
  failure_code?: string | null;
};

export type LiveRefs = {
  profiles: Record<string, ProfileRef>;
  communities: Record<string, { name: string; slug: string }>;
};

export type BroadcastList = LiveRefs & { items: Broadcast[] };
export type BroadcastDetail = LiveRefs & { broadcast: Broadcast };

/** Live Discovery: the live list plus what personalises it (GL-ADR-044). */
export type LiveDiscover = BroadcastList & { interests: string[]; following: string[] };

/** The discovery thumbnail of a live (null: none yet; cards show the topic art). */
export function thumbnailUrl(b: Pick<Broadcast, "id" | "thumbnail_at">): string | null {
  return b.thumbnail_at ? `/api/live/thumbnail/${b.id}?v=${encodeURIComponent(b.thumbnail_at)}` : null;
}

export type StageSeat = { token: string; url: string; identity: string };
/**
 * The vertical live stage (9:16, like TikTok) sized for desktop: as tall as
 * the screen allows below the app bar, never wider than its column or 484 px.
 */
export const LIVE_STAGE = "mx-auto aspect-[9/16] w-[min(100%,calc((100dvh-8.5rem)*9/16),484px)]";

/** A landscape live is a big 16:9 screen: as wide as the column, as tall as the viewport allows. */
export const LIVE_STAGE_WIDE = "mx-auto aspect-video w-[min(100%,calc((100dvh-8.5rem)*16/9))]";

/** The player frame for a live's orientation. */
export function liveStage(orientation: "LANDSCAPE" | "PORTRAIT"): string {
  return orientation === "LANDSCAPE" ? LIVE_STAGE_WIDE : LIVE_STAGE;
}

export type PlaybackGrant = {
  /** Low-latency WebRTC seat (subscribe-only in the stage SFU room), when offered. */
  webrtc?: { url: string; token: string }; url: string; grant: string; expires_at: string };
export type LiveTicket = { ticket: string; expires_at: string; can_chat: boolean; ws_url: string };

export function audiencesForLive(origin: LiveOrigin): LiveAudience[] {
  if (origin === "COMMUNITY") return ["MEMBERS", "PUBLIC"];
  if (origin === "CHANNEL") return ["CHANNEL"];
  return ["PUBLIC", "FOLLOWERS", "FRIENDS"];
}

export const watchable = (s: LiveState) => s === "LIVE" || s === "RECONNECTING";
export const LIVE_REACTIONS = ["heart", "fire", "clap", "laugh", "wow"] as const;
export const LIVE_REACTION_EMOJI: Record<(typeof LIVE_REACTIONS)[number], string> = { heart: "❤️", fire: "🔥", clap: "👏", laugh: "😂", wow: "😮" };
