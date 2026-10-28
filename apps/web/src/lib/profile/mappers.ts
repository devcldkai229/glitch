import type { TopicKey } from "@/data/onboarding/topics";
import type {
  BlockedUser,
  ProfileAvatar,
  ProfileIdentity,
  ProfilePreferences,
  SessionAudit,
  UserStatus,
  ProfileVisibility,
  DigestFrequency,
  BlockReason,
  SessionStatus,
} from "@/data/profile/types";
import type {
  BlockListItemDto,
  MeProfile,
  PatchMeBody,
  PreferencesDto,
  SessionItemDto,
} from "@/lib/api/identity-types";
import { getFakeObjectPreview } from "@/lib/api/fake-identity-client";
import { DICEBEAR_STYLE, dicebearPreviewUrl } from "@/lib/dicebear";

export function avatarPreviewFromMe(
  me: MeProfile,
  signedObjectUrl?: string | null,
): ProfileAvatar {
  if (me.avatar_kind === "OBJECT" && me.avatar_object_key) {
    const preview =
      signedObjectUrl ||
      getFakeObjectPreview(me.avatar_object_key) ||
      dicebearPreviewUrl(me.avatar_seed ?? "nexus");
    return {
      kind: "OBJECT",
      previewUrl: preview,
      objectUrl: preview.startsWith("blob:") ? preview : undefined,
    };
  }
  const seed = me.avatar_seed ?? "nexus";
  const style = me.avatar_style ?? DICEBEAR_STYLE;
  return {
    kind: "DICEBEAR",
    style,
    seed,
    previewUrl: dicebearPreviewUrl(seed),
  };
}

export function meToIdentityView(
  me: MeProfile,
  interests: string[],
  signedObjectUrl?: string | null,
): ProfileIdentity {
  return {
    id: me.id,
    displayName: me.display_name,
    handle: me.handle,
    bio: me.bio ?? "",
    locale: me.locale ?? "en",
    timezone: me.timezone ?? "UTC",
    status: me.status as UserStatus,
    visibility: me.profile_visibility as ProfileVisibility,
    createdAt: me.created_at,
    avatar: avatarPreviewFromMe(me, signedObjectUrl),
    interests: interests as TopicKey[],
  };
}

/** Fields Identity PATCH /me accepts — never includes profile_visibility. */
export function identityPatchFromView(
  identity: Pick<
    ProfileIdentity,
    "displayName" | "handle" | "bio" | "locale" | "timezone"
  >,
): PatchMeBody {
  return {
    display_name: identity.displayName,
    handle: identity.handle,
    bio: identity.bio,
    locale: identity.locale,
    timezone: identity.timezone,
  };
}

export function prefsDtoToView(p: PreferencesDto): ProfilePreferences {
  return {
    allow_dm: p.allow_dm,
    allow_mentions: p.allow_mentions,
    allow_discovery: p.allow_discovery,
    allow_behavior_tracking: p.allow_behavior_tracking,
    allow_ai_features: p.allow_ai_features,
    allow_model_training: p.allow_model_training,
    safety_filter_level: Math.min(
      3,
      Math.max(0, p.safety_filter_level),
    ) as 0 | 1 | 2 | 3,
    notify_push: p.notify_push,
    notify_email: p.notify_email,
    digest_frequency: p.digest_frequency as DigestFrequency,
    version: p.version,
  };
}

export function prefsViewToPatch(p: ProfilePreferences) {
  return {
    version: p.version,
    allow_dm: p.allow_dm,
    allow_mentions: p.allow_mentions,
    allow_discovery: p.allow_discovery,
    allow_behavior_tracking: p.allow_behavior_tracking,
    allow_ai_features: p.allow_ai_features,
    allow_model_training: p.allow_model_training,
    safety_filter_level: p.safety_filter_level,
    notify_push: p.notify_push,
    notify_email: p.notify_email,
    digest_frequency: p.digest_frequency,
  };
}

export function blockListItemToView(
  item: BlockListItemDto,
  avatarSeedFallback?: string,
): BlockedUser {
  const seed = avatarSeedFallback ?? item.handle ?? "nexus";
  return {
    id: item.blocked_user_id,
    displayName: item.display_name || item.handle || "Unknown",
    handle: item.handle || "unknown",
    avatarUrl: dicebearPreviewUrl(seed),
    blockedAt: item.created_at,
    expiresAt: item.expires_at ?? null,
    reason_code: (item.reason_code as BlockReason) || "USER_CHOICE",
  };
}

export function sessionItemToView(item: SessionItemDto): SessionAudit {
  return {
    id: item.id,
    deviceLabel: item.device_label || "Unknown device",
    startedAt: item.started_at,
    lastActivityAt: item.last_active_at || item.started_at,
    status: item.session_status as SessionStatus,
    isCurrent: item.current_session,
  };
}
