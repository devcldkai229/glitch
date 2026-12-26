/** Publishing wire types (GL-ADR-038), as /api/bff/glints and /api/gw/publishing return them. */

import type { ProfileRef } from "@/lib/community/mappers";

export type Origin = "PERSONAL" | "COMMUNITY" | "CHANNEL";
export type Format = "TEXT" | "PHOTO" | "GALLERY" | "VIDEO" | "AUDIO" | "POLL";
export type Audience = "ONLY_ME" | "FOLLOWERS" | "FRIENDS" | "PUBLIC" | "MEMBERS" | "CHANNEL";
export type GlintState =
  | "DRAFT"
  | "PROCESSING"
  | "FAILED_PROCESSING"
  | "PUBLISHED"
  | "ARCHIVED"
  | "REMOVED"
  | "EXPIRED"
  | "DELETED";

export const REACTION_KEYS = ["like", "fire", "laugh", "wow", "sad", "clap"] as const;
export type ReactionKey = (typeof REACTION_KEYS)[number];
export const REACTION_EMOJI: Record<ReactionKey, string> = {
  like: "❤️",
  fire: "🔥",
  laugh: "😂",
  wow: "😮",
  sad: "😢",
  clap: "👏",
};

export type GlintMedia = {
  position: number;
  asset_id: string;
  kind: "IMAGE" | "VIDEO" | "AUDIO";
  state: string;
  alt_text: string | null;
  width: number | null;
  height: number | null;
  duration_ms: number | null;
  /** profile → short-lived signed URL (display, thumb, 720p, 360p, aac). */
  urls: Record<string, string>;
  poster_url: string;
};

export type Placement = {
  id: string;
  glint_id: string;
  surface_type: "COMMUNITY_FEATURED" | "CHANNEL_PINNED" | "PROFILE_PINNED";
  surface_id: string;
  placed_by: string;
  rank: number;
  placed_at: string;
};

export type Glint = {
  id: string;
  author_user_id: string;
  origin_type: Origin;
  community_id: string | null;
  channel_id: string | null;
  format: Format;
  title: string | null;
  caption: string;
  audience: Audience;
  discoverable: boolean;
  allow_comments: boolean;
  state: GlintState;
  published_at: string | null;
  expires_at: string | null;
  reaction_count: number;
  comment_count: number;
  created_at: string;
  updated_at: string;
  version: number;
  topics: string[];
  media: GlintMedia[];
  poll: { position: number; label: string; votes: number }[];
  my_reactions: ReactionKey[];
  bookmarked: boolean;
  my_vote: number | null;
  placement: Placement | null;
  can_manage: boolean;
  /** Relay (M4): the Glint this one answers, embedded only when the viewer may see it. */
  parent_glint_id: string | null;
  root_glint_id: string | null;
  relay_kind: RelayKind | null;
  relay_depth: number;
  allow_relay: boolean;
  allow_remix: boolean;
  parent: Glint | null;
  /** There is a parent the viewer may not see: show no metadata about it. */
  parent_unavailable: boolean;
  /** Drop-In call to action toward a voice room of the Glint's community. */
  cta: { type: "VOICE_CHANNEL" | "BROADCAST"; target_id: string } | null;
};

export type RelayKind = "RELAY" | "REMIX";

export type CollectionKind = "COLLAB" | "TRAIL";
export type CollectionVisibility = "PUBLIC" | "FOLLOWERS" | "ONLY_ME";

export type Collection = {
  id: string;
  owner_user_id: string;
  kind: CollectionKind;
  title: string;
  description: string;
  visibility: CollectionVisibility;
  created_at: string;
  updated_at: string;
  version: number;
};

export type CollectionItem = {
  glint: Glint;
  position: number;
  state: "PENDING" | "APPROVED";
  added_by: string;
  milestone: string | null;
};

export type CollectionDetail = Collection &
  GlintRefs & {
    role: "OWNER" | "CONTRIBUTOR" | "INVITED" | "";
    items: CollectionItem[];
    contributors: { user_id: string; state: "INVITED" | "ACTIVE" | "LEFT" | "DECLINED"; created_at: string }[];
  };

export type CollectionList = Pick<GlintRefs, "profiles"> & { items?: Collection[]; owned?: Collection[]; joined?: Collection[]; invites?: Collection[] };

/** Signals last 24 h (the server accepts 1..72 h). */
export const SIGNAL_HOURS = 24;

/** Names the BFF attaches so cards can label author and provenance. */
export type GlintRefs = {
  profiles: Record<string, ProfileRef>;
  communities: Record<string, { name: string; slug: string }>;
  channels: Record<string, { name: string }>;
};

export type GlintPage = GlintRefs & {
  items: Glint[];
  pinned: Glint[];
  next_cursor?: string;
};

export type GlintDetail = GlintRefs & { glint: Glint };

export type GlintComment = {
  id: string;
  glint_id: string;
  author_user_id: string;
  parent_id: string | null;
  body: string;
  state: "VISIBLE" | "DELETED" | "REMOVED";
  reply_count: number;
  created_at: string;
  mine: boolean;
};

export type CommentPage = Pick<GlintRefs, "profiles"> & { items: GlintComment[]; next_cursor?: string };

export type UploadState = "PENDING_UPLOAD" | "UPLOADED" | "SCANNING" | "PROCESSING" | "READY" | "FAILED" | "REJECTED" | "DELETED";

export type UploadInfo = {
  asset_id: string;
  kind: "IMAGE" | "VIDEO" | "AUDIO";
  state: UploadState;
  content_type: string;
  size: number;
  failure_code: string | null;
};

/** Upload types the server accepts (Publishing KindOf). */
export const UPLOAD_TYPES: Record<string, "IMAGE" | "VIDEO" | "AUDIO"> = {
  "image/jpeg": "IMAGE",
  "image/png": "IMAGE",
  "image/webp": "IMAGE",
  "image/gif": "IMAGE",
  "video/mp4": "VIDEO",
  "video/webm": "VIDEO",
  "video/quicktime": "VIDEO",
  "audio/mpeg": "AUDIO",
  "audio/mp4": "AUDIO",
  "audio/ogg": "AUDIO",
  "audio/wav": "AUDIO",
  "audio/webm": "AUDIO",
};

export const UPLOAD_MAX_BYTES = { IMAGE: 20 << 20, VIDEO: 500 << 20, AUDIO: 100 << 20 } as const;

/** Audiences a destination allows (mirror of the server rule, for the picker only). */
export function audiencesFor(origin: Origin): Audience[] {
  if (origin === "COMMUNITY") return ["MEMBERS", "PUBLIC"];
  if (origin === "CHANNEL") return ["CHANNEL"];
  return ["PUBLIC", "FOLLOWERS", "FRIENDS", "ONLY_ME"];
}

/** Media kinds a format needs (mirror of glint.CheckMedia, for the composer only). */
export function mediaFits(format: Format, kinds: Array<"IMAGE" | "VIDEO" | "AUDIO">): boolean {
  const n = (k: string) => kinds.filter((x) => x === k).length;
  switch (format) {
    case "TEXT":
    case "POLL":
      return kinds.length === 0;
    case "PHOTO":
      return kinds.length === 1 && n("IMAGE") === 1;
    case "GALLERY":
      return kinds.length >= 2 && kinds.length <= 10 && n("IMAGE") === kinds.length;
    case "VIDEO":
      return kinds.length === 1 && n("VIDEO") === 1;
    case "AUDIO":
      return n("AUDIO") === 1 && kinds.length <= 2 && n("IMAGE") === kinds.length - 1;
  }
}
