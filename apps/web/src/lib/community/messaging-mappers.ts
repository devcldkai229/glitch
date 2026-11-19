/**
 * Presentation ↔ Messaging plan §2 wire DTO (stub only — no network).
 * Future live client maps through these shapes; fixtures stay richer.
 */

import type {
  SampleAttachment,
  SampleMessage,
  SampleReaction,
} from "../../data/community/types";

/** Wire DTO from messaging-api-plan §2 (snake_case). */
export type MessageWireDto = {
  id: string;
  channel_id: string;
  seq: number;
  author_id: string;
  kind: string;
  body: string | null;
  format: string;
  reply_to: { id: string; seq: number; author_id: string } | null;
  thread: { id: string; reply_count: number; last_reply_seq: number } | null;
  attachments: Array<{
    position: number;
    id: string;
    content_type: string;
    size_bytes: number;
    width_px?: number | null;
    height_px?: number | null;
    original_filename: string;
    scan_state: string;
  }>;
  reactions: Array<{ emoji: string; count: number; me: boolean }>;
  edited_at: string | null;
  deleted: boolean;
  pinned: boolean;
  created_at: string;
  version: number;
};

export function messageToWirePreview(m: SampleMessage): MessageWireDto {
  const deleted = m.status === "DELETED" || Boolean(m.deletedAt);
  return {
    id: m.id,
    channel_id: m.channelId,
    seq: m.seq ?? 0,
    author_id: m.authorId,
    kind: m.kind ?? "USER",
    body: deleted ? null : m.body,
    format: m.format ?? "PLAIN",
    reply_to: m.replyTo
      ? {
          id: m.replyTo.id,
          seq: m.replyTo.seq,
          author_id: m.replyTo.authorId,
        }
      : null,
    thread:
      m.threadReplyCount && m.threadReplyCount > 0
        ? {
            id: m.id,
            reply_count: m.threadReplyCount,
            last_reply_seq: m.seq ?? 0,
          }
        : null,
    attachments: m.attachments.map((a, i) => attachmentToWire(a, i)),
    reactions: m.reactions.map(reactionToWire),
    edited_at: m.editedAt ?? null,
    deleted,
    pinned: Boolean(m.pinned),
    created_at: m.createdAt,
    version: m.version ?? 1,
  };
}

export function messageFromWirePreview(dto: MessageWireDto): SampleMessage {
  return {
    id: dto.id,
    channelId: dto.channel_id,
    authorId: dto.author_id,
    body: dto.body ?? "",
    createdAt: dto.created_at,
    seq: dto.seq,
    kind: dto.kind as SampleMessage["kind"],
    format: dto.format as SampleMessage["format"],
    status: dto.deleted ? "DELETED" : "ACTIVE",
    version: dto.version,
    contentRevision: dto.edited_at ? 2 : 1,
    editedAt: dto.edited_at,
    deletedAt: dto.deleted ? dto.edited_at ?? dto.created_at : null,
    pinned: dto.pinned,
    threadReplyCount: dto.thread?.reply_count,
    replyTo: dto.reply_to
      ? {
          id: dto.reply_to.id,
          seq: dto.reply_to.seq,
          authorId: dto.reply_to.author_id,
          excerpt: "",
        }
      : null,
    reactions: dto.reactions.map(reactionFromWire),
    attachments: dto.attachments.map(attachmentFromWire),
    sendState: "LOCAL",
    moderationState: "VISIBLE",
  };
}

function reactionToWire(r: SampleReaction) {
  return { emoji: r.emoji, count: r.count, me: Boolean(r.me) };
}

function reactionFromWire(r: {
  emoji: string;
  count: number;
  me: boolean;
}): SampleReaction {
  return { emoji: r.emoji, count: r.count, me: r.me };
}

function attachmentToWire(a: SampleAttachment, position: number) {
  if (a.kind === "image") {
    return {
      position,
      id: `att-${position}-${a.src.slice(-8)}`,
      content_type: "image/webp",
      size_bytes: 0,
      original_filename: a.alt || "image",
      scan_state: "CLEAN",
    };
  }
  if (a.kind === "file") {
    return {
      position,
      id: `att-file-${position}`,
      content_type: "application/octet-stream",
      size_bytes: 0,
      original_filename: a.filename,
      scan_state: a.scanState ?? "CLEAN",
    };
  }
  if (a.kind === "link_preview") {
    return {
      position,
      id: `att-link-${position}`,
      content_type: "text/uri-list",
      size_bytes: 0,
      original_filename: a.title,
      scan_state: a.scanState ?? "CLEAN",
    };
  }
  return {
    position,
    id: `att-code-${position}`,
    content_type: "text/plain",
    size_bytes: a.code.length,
    original_filename: `${a.language}.txt`,
    scan_state: a.scanState ?? "CLEAN",
  };
}

function attachmentFromWire(a: MessageWireDto["attachments"][number]): SampleAttachment {
  if (a.content_type.startsWith("image/")) {
    return {
      kind: "image",
      src: "",
      alt: a.original_filename,
    };
  }
  return {
    kind: "file",
    filename: a.original_filename,
    sizeLabel: `${Math.round(a.size_bytes / 1024)} KB`,
  };
}
