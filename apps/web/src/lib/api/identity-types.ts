/**
 * Identity HTTP DTO shapes — match Go handlers under
 * services/identity/internal/adapters/inbound/http.
 */

export type MeProfile = {
  id: string;
  handle: string;
  display_name: string;
  status: string;
  profile_visibility: string;
  bio?: string | null;
  locale?: string | null;
  timezone?: string | null;
  avatar_kind: string;
  avatar_style?: string | null;
  avatar_seed?: string | null;
  avatar_object_key?: string | null;
  onboarding_completed_at?: string | null;
  last_seen_at?: string | null;
  created_at: string;
  updated_at: string;
};

export type PatchMeBody = {
  display_name?: string;
  handle?: string;
  bio?: string;
  locale?: string;
  timezone?: string;
  profile_visibility?: string;
  avatar_kind?: string;
  avatar_style?: string;
  avatar_seed?: string;
};

export type PreferencesDto = {
  allow_dm: boolean;
  allow_mentions: boolean;
  allow_discovery: boolean;
  allow_behavior_tracking: boolean;
  allow_ai_features: boolean;
  allow_model_training: boolean;
  safety_filter_level: number;
  notify_push: boolean;
  notify_email: boolean;
  digest_frequency: string;
  privacy_policy_version?: string | null;
  consent_updated_at?: string | null;
  version: number;
};

export type PatchPreferencesBody = {
  version: number;
  allow_dm?: boolean;
  allow_mentions?: boolean;
  allow_discovery?: boolean;
  allow_behavior_tracking?: boolean;
  allow_ai_features?: boolean;
  allow_model_training?: boolean;
  safety_filter_level?: number;
  notify_push?: boolean;
  notify_email?: boolean;
  digest_frequency?: string;
};

export type InterestsPutBody = {
  topic_keys: string[];
};

export type InterestsPutResponse = {
  topic_keys: string[];
};

export type BlockListItemDto = {
  id: string;
  blocked_user_id: string;
  handle?: string;
  display_name?: string;
  avatar_kind?: string;
  avatar_seed?: string | null;
  avatar_object_key?: string | null;
  reason_code?: string | null;
  expires_at?: string | null;
  created_at: string;
  updated_at: string;
  version: number;
};

export type BlockDto = {
  id: string;
  blocked_user_id: string;
  reason_code?: string | null;
  expires_at?: string | null;
  created_at: string;
  updated_at: string;
  version: number;
};

export type CreateBlockBody = {
  blocked_user_id: string;
  expires_at?: string | null;
};

export type CursorList<T> = {
  items: T[];
  next_cursor?: string;
};

export type SessionItemDto = {
  id: string;
  device_label?: string | null;
  started_at: string;
  last_active_at?: string | null;
  revoked_at?: string | null;
  revocation_reason?: string | null;
  session_status: string;
  current_session: boolean;
};

export type DeletionRequestDto = {
  id: string;
  state: string;
  scheduled_for?: string | null;
  requested_at: string;
  legal_hold: boolean;
  version: number;
};

export type AvatarUploadIntentResponse = {
  object_key: string;
  upload_url: string;
  expires_in: number;
  max_bytes: number;
  content_type: string;
};

export type AvatarAccessResponse = {
  url: string;
  expires_in: number;
};

export type DiceBearBody = {
  style: string;
  seed: string;
};
