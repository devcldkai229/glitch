import {
  PROFILE_BLOCK_CANDIDATES,
  PROFILE_FIXTURE_BLOCKED,
  PROFILE_FIXTURE_IDS,
  PROFILE_FIXTURE_IDENTITY,
  PROFILE_FIXTURE_PREFERENCES,
  PROFILE_FIXTURE_SESSIONS,
} from "@/data/profile/fixtures";
import type { IdentityClient } from "@/lib/api/identity-client";
import { IdentityApiError } from "@/lib/api/errors";
import type {
  BlockDto,
  BlockListItemDto,
  CreateBlockBody,
  CursorList,
  DeletionRequestDto,
  DiceBearBody,
  InterestsPutResponse,
  MeProfile,
  PatchMeBody,
  PatchPreferencesBody,
  PreferencesDto,
  SessionItemDto,
} from "@/lib/api/identity-types";
import { DICEBEAR_STYLE, dicebearPreviewUrl } from "@/lib/dicebear";

const UUID_RE =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

type DirectoryUser = {
  id: string;
  handle: string;
  display_name: string;
  avatar_seed: string;
};

type BlockRow = BlockListItemDto & { avatar_seed: string };

type MemDb = {
  me: MeProfile;
  interests: string[];
  prefs: PreferencesDto;
  blocks: BlockRow[];
  sessions: SessionItemDto[];
  directory: DirectoryUser[];
  /** object_key → preview data URL / blob URL */
  objectPreviews: Map<string, string>;
  deletionsByKey: Map<string, DeletionRequestDto>;
  deletionList: DeletionRequestDto[];
};

function nowIso() {
  return new Date().toISOString();
}

function seedDb(): MemDb {
  const id = PROFILE_FIXTURE_IDENTITY;
  const me: MeProfile = {
    id: id.id,
    handle: id.handle,
    display_name: id.displayName,
    status: id.status,
    profile_visibility: id.visibility,
    bio: id.bio,
    locale: id.locale,
    timezone: id.timezone,
    avatar_kind: id.avatar.kind,
    avatar_style: id.avatar.kind === "DICEBEAR" ? id.avatar.style : null,
    avatar_seed: id.avatar.kind === "DICEBEAR" ? id.avatar.seed : null,
    avatar_object_key: null,
    onboarding_completed_at: "2026-06-14T09:00:00Z",
    last_seen_at: "2026-10-25T08:40:00Z",
    created_at: id.createdAt,
    updated_at: id.createdAt,
  };

  const prefs: PreferencesDto = {
    ...PROFILE_FIXTURE_PREFERENCES,
    safety_filter_level: PROFILE_FIXTURE_PREFERENCES.safety_filter_level,
    digest_frequency: PROFILE_FIXTURE_PREFERENCES.digest_frequency,
    version: PROFILE_FIXTURE_PREFERENCES.version,
  };

  const blocks: BlockRow[] = [
    {
      id: PROFILE_FIXTURE_IDS.blockJordan,
      blocked_user_id: PROFILE_FIXTURE_IDS.jordan,
      handle: "jordanhale",
      display_name: "Jordan Hale",
      reason_code: "USER_CHOICE",
      expires_at: null,
      created_at: PROFILE_FIXTURE_BLOCKED[0].blockedAt,
      updated_at: PROFILE_FIXTURE_BLOCKED[0].blockedAt,
      version: 1,
      avatar_seed: "ember",
    },
    {
      id: PROFILE_FIXTURE_IDS.blockRiley,
      blocked_user_id: PROFILE_FIXTURE_IDS.riley,
      handle: "rileychen",
      display_name: "Riley Chen",
      reason_code: "SAFETY",
      expires_at: PROFILE_FIXTURE_BLOCKED[1].expiresAt,
      created_at: PROFILE_FIXTURE_BLOCKED[1].blockedAt,
      updated_at: PROFILE_FIXTURE_BLOCKED[1].blockedAt,
      version: 1,
      avatar_seed: "flux",
    },
  ];

  const sessions: SessionItemDto[] = PROFILE_FIXTURE_SESSIONS.map((s) => ({
    id: s.id,
    device_label: s.deviceLabel,
    started_at: s.startedAt,
    last_active_at: s.lastActivityAt,
    revoked_at: s.status === "REVOKED" ? s.lastActivityAt : null,
    revocation_reason: s.status === "REVOKED" ? "USER_REVOKED" : null,
    session_status: s.status,
    current_session: s.isCurrent,
  }));

  const directory: DirectoryUser[] = [
    ...PROFILE_FIXTURE_BLOCKED.map((b, i) => ({
      id: b.id,
      handle: b.handle,
      display_name: b.displayName,
      avatar_seed: i === 0 ? "ember" : "flux",
    })),
    ...PROFILE_BLOCK_CANDIDATES.map((c) => ({
      id: c.id,
      handle: c.handle,
      display_name: c.displayName,
      avatar_seed:
        c.handle === "samoko"
          ? "harbor"
          : c.handle === "mirasoto"
            ? "willow"
            : "glyph",
    })),
  ];

  return {
    me,
    interests: [...id.interests],
    prefs,
    blocks,
    sessions,
    directory,
    objectPreviews: new Map(),
    deletionsByKey: new Map(),
    deletionList: [],
  };
}

let db: MemDb = seedDb();

export function resetFakeIdentityDb() {
  db = seedDb();
}

export function getFakeObjectPreview(objectKey: string): string | undefined {
  return db.objectPreviews.get(objectKey);
}

export function getFakeDeletionHistory(): DeletionRequestDto[] {
  return [...db.deletionList];
}

function requireUuid(id: string, field: string) {
  if (!UUID_RE.test(id)) {
    throw new IdentityApiError(
      400,
      "invalid_input",
      `${field} must be a UUID`,
    );
  }
}

function touchMe(patch: Partial<MeProfile>): MeProfile {
  db.me = { ...db.me, ...patch, updated_at: nowIso() };
  return structuredClone(db.me);
}

/**
 * In-process Identity mock — same DTO contracts as live HTTP handlers.
 * Access token is ignored (Profile demo only).
 */
export const fakeIdentityClient: IdentityClient = {
  async getMe() {
    return structuredClone(db.me);
  },

  async patchMe(_token, body: PatchMeBody) {
    const next: Partial<MeProfile> = {};
    if (body.display_name !== undefined) next.display_name = body.display_name;
    if (body.handle !== undefined) next.handle = body.handle.toLowerCase();
    if (body.bio !== undefined) next.bio = body.bio;
    if (body.locale !== undefined) next.locale = body.locale;
    if (body.timezone !== undefined) next.timezone = body.timezone;
    if (body.avatar_kind !== undefined) next.avatar_kind = body.avatar_kind;
    if (body.avatar_style !== undefined) next.avatar_style = body.avatar_style;
    if (body.avatar_seed !== undefined) next.avatar_seed = body.avatar_seed;
    return touchMe(next);
  },

  async getPreferences() {
    return structuredClone(db.prefs);
  },

  async patchPreferences(_token, body: PatchPreferencesBody) {
    if (body.version !== db.prefs.version) {
      throw new IdentityApiError(
        409,
        "conflict",
        "preferences version mismatch",
      );
    }
    db.prefs = {
      ...db.prefs,
      allow_dm: body.allow_dm ?? db.prefs.allow_dm,
      allow_mentions: body.allow_mentions ?? db.prefs.allow_mentions,
      allow_discovery: body.allow_discovery ?? db.prefs.allow_discovery,
      allow_behavior_tracking:
        body.allow_behavior_tracking ?? db.prefs.allow_behavior_tracking,
      allow_ai_features: body.allow_ai_features ?? db.prefs.allow_ai_features,
      allow_model_training:
        body.allow_model_training ?? db.prefs.allow_model_training,
      safety_filter_level:
        body.safety_filter_level ?? db.prefs.safety_filter_level,
      notify_push: body.notify_push ?? db.prefs.notify_push,
      notify_email: body.notify_email ?? db.prefs.notify_email,
      digest_frequency: body.digest_frequency ?? db.prefs.digest_frequency,
      version: db.prefs.version + 1,
      consent_updated_at: nowIso(),
    };
    return structuredClone(db.prefs);
  },

  async getInterests() {
    return { topic_keys: [...db.interests] };
  },

  async putInterests(_token, body): Promise<InterestsPutResponse> {
    const keys = [...new Set(body.topic_keys)];
    db.interests = keys;
    return { topic_keys: [...keys] };
  },

  async listBlocks(): Promise<CursorList<BlockListItemDto>> {
    const items: BlockListItemDto[] = db.blocks.map((row) => ({
      id: row.id,
      blocked_user_id: row.blocked_user_id,
      handle: row.handle,
      display_name: row.display_name,
      reason_code: row.reason_code,
      expires_at: row.expires_at,
      created_at: row.created_at,
      updated_at: row.updated_at,
      version: row.version,
    }));
    return { items };
  },

  async createBlock(_token, body: CreateBlockBody): Promise<BlockDto> {
    requireUuid(body.blocked_user_id, "blocked_user_id");
    if (body.blocked_user_id === db.me.id) {
      throw new IdentityApiError(400, "invalid_input", "cannot block yourself");
    }
    const existing = db.blocks.find(
      (b) => b.blocked_user_id === body.blocked_user_id,
    );
    if (existing) {
      return {
        id: existing.id,
        blocked_user_id: existing.blocked_user_id,
        reason_code: existing.reason_code,
        expires_at: existing.expires_at,
        created_at: existing.created_at,
        updated_at: existing.updated_at,
        version: existing.version,
      };
    }
    const dir = db.directory.find((d) => d.id === body.blocked_user_id);
    if (!dir) {
      throw new IdentityApiError(404, "not_found", "user not found");
    }
    const ts = nowIso();
    const row: BlockRow = {
      id: crypto.randomUUID(),
      blocked_user_id: body.blocked_user_id,
      handle: dir.handle,
      display_name: dir.display_name,
      reason_code: "USER_CHOICE",
      expires_at: body.expires_at ?? null,
      created_at: ts,
      updated_at: ts,
      version: 1,
      avatar_seed: dir.avatar_seed,
    };
    db.blocks.unshift(row);
    return {
      id: row.id,
      blocked_user_id: row.blocked_user_id,
      reason_code: row.reason_code,
      expires_at: row.expires_at,
      created_at: row.created_at,
      updated_at: row.updated_at,
      version: row.version,
    };
  },

  async deleteBlock(_token, blockedUserId: string) {
    requireUuid(blockedUserId, "userId");
    const before = db.blocks.length;
    db.blocks = db.blocks.filter((b) => b.blocked_user_id !== blockedUserId);
    if (db.blocks.length === before) {
      // Real API is idempotent No Content even if missing — match soft success
      return;
    }
  },

  async listSessions(): Promise<CursorList<SessionItemDto>> {
    return { items: structuredClone(db.sessions) };
  },

  async requestDeletion(
    _token,
    idempotencyKey: string,
  ): Promise<DeletionRequestDto> {
    requireUuid(idempotencyKey, "Idempotency-Key");
    const prior = db.deletionsByKey.get(idempotencyKey);
    if (prior) return structuredClone(prior);
    if (db.deletionList.some((d) => d.state === "SCHEDULED")) {
      throw new IdentityApiError(
        409,
        "conflict",
        "an open deletion request already exists",
      );
    }
    const scheduled = new Date();
    scheduled.setUTCDate(scheduled.getUTCDate() + 30);
    const req: DeletionRequestDto = {
      id: crypto.randomUUID(),
      state: "SCHEDULED",
      scheduled_for: scheduled.toISOString(),
      requested_at: nowIso(),
      legal_hold: false,
      version: 1,
    };
    db.deletionsByKey.set(idempotencyKey, req);
    db.deletionList.push(req);
    touchMe({ status: "DELETION_PENDING" });
    return structuredClone(req);
  },

  async avatarUploadIntent(_token, contentType: string, size: number) {
    if (size > 5 * 1024 * 1024) {
      throw new IdentityApiError(400, "invalid_input", "file too large");
    }
    const object_key = `avatars/${db.me.id}/${crypto.randomUUID()}`;
    return {
      object_key,
      upload_url: `mock://upload/${object_key}`,
      expires_in: 900,
      max_bytes: 5 * 1024 * 1024,
      content_type: contentType,
    };
  },

  async avatarComplete(_token, objectKey: string) {
    if (!objectKey) {
      throw new IdentityApiError(400, "invalid_input", "object_key required");
    }
    return touchMe({
      avatar_kind: "OBJECT",
      avatar_object_key: objectKey,
      avatar_style: null,
      avatar_seed: null,
    });
  },

  async avatarDicebear(_token, body: DiceBearBody) {
    return touchMe({
      avatar_kind: "DICEBEAR",
      avatar_style: body.style || DICEBEAR_STYLE,
      avatar_seed: body.seed,
      avatar_object_key: null,
    });
  },

  async avatarAccess() {
    if (db.me.avatar_kind === "OBJECT" && db.me.avatar_object_key) {
      const url =
        db.objectPreviews.get(db.me.avatar_object_key) ??
        dicebearPreviewUrl("nexus");
      return { url, expires_in: 900 };
    }
    if (db.me.avatar_kind === "DICEBEAR" && db.me.avatar_seed) {
      return {
        url: dicebearPreviewUrl(db.me.avatar_seed),
        expires_in: 900,
      };
    }
    return { url: dicebearPreviewUrl("nexus"), expires_in: 900 };
  },
};

/** Register a local preview for a mock object key (upload simulation). */
export function registerFakeObjectPreview(objectKey: string, previewUrl: string) {
  db.objectPreviews.set(objectKey, previewUrl);
}

export function getBlockAvatarSeed(blockedUserId: string): string | undefined {
  return db.blocks.find((b) => b.blocked_user_id === blockedUserId)?.avatar_seed;
}
