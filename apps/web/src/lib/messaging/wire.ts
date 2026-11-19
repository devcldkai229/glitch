/**
 * Live Messaging wire shapes as the BFF returns them (`/api/messaging/*`).
 * Mirrors services/messaging internal/adapters/inbound/http (messageJSON,
 * threadJSON, …) plus the BFF's `profiles` map. Type-only leaf module.
 */

export type ProfileWire = {
  displayName: string;
  handle: string;
  lettermark?: string;
  /** DiceBear seed when the user picked a generated avatar. */
  avatarSeed?: string | null;
};

export type ProfilesWire = Record<string, ProfileWire>;

export type AttachmentWire = {
  id: string;
  position: number;
  filename: string;
  content_type: string;
  size: number;
  width: number | null;
  height: number | null;
  scan_state: string;
};

export type MessageWire = {
  id: string;
  channel_id: string;
  seq: number;
  author_id: string | null;
  kind: string;
  body: string | null;
  format: string;
  reply_to: { id: string; seq: number; author_id: string | null; snippet?: string } | null;
  thread: { id: string; reply_count: number; last_reply_seq: number | null } | null;
  attachments: AttachmentWire[];
  reactions: Array<{ emoji: string; count: number; me: boolean }>;
  edited_at: string | null;
  deleted: boolean;
  pinned: boolean;
  created_at: string;
  version: number;
};

export type ThreadStateWire = "OPEN" | "LOCKED" | "ARCHIVED";

export type ThreadWire = {
  id: string;
  channel_id: string;
  root_message_id: string;
  created_by: string;
  name: string | null;
  state: ThreadStateWire;
  reply_count: number;
  last_reply_seq: number | null;
  archived_at: string | null;
  locked_at: string | null;
  created_at: string;
  updated_at: string;
  version: number;
};

export type HistoryWire = {
  items: MessageWire[];
  reset: boolean;
  has_more_before?: boolean;
  has_more_after?: boolean;
  profiles: ProfilesWire;
};

export type ThreadRepliesWire = {
  thread: ThreadWire;
  items: MessageWire[];
  has_more: boolean;
  profiles: ProfilesWire;
};

export type PinsWire = {
  items: Array<{ message: MessageWire; pinned_at: string; pinned_by: string }>;
  profiles: ProfilesWire;
};

export type ReactorsWire = {
  emoji: string;
  user_ids: string[];
  next_cursor: string | null;
  profiles: ProfilesWire;
};

export type RevisionsWire = {
  items: Array<{
    revision: number;
    previous_body: string | null;
    new_body: string | null;
    edited_at: string;
    editor_id: string | null;
  }>;
  next_before: number | null;
  profiles: ProfilesWire;
};

/** Upstream / BFF error body. */
export type ErrorWire = { error: string; message: string };
