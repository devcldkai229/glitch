import type { ProfileState } from "@/lib/profile/types";
import type { IdentityClient } from "@/lib/api/identity-client";
import { IdentityApiError } from "@/lib/api/errors";
import type { BlockListItemDto, CursorList, MeProfile, PreferencesDto, SessionItemDto } from "@/lib/api/identity-types";
import {
  blockListItemToView,
  identityPatchFromView,
  meToIdentityView,
  prefsDtoToView,
  prefsViewToPatch,
  sessionItemToView,
} from "@/lib/profile/mappers";
import { getProfileIdentityClient } from "@/lib/profile/profile-client";
import type { ProfileIdentity, ProfilePreferences } from "@/lib/profile/types";
import type { TopicKey } from "@/data/onboarding/topics";
import { DICEBEAR_STYLE } from "@/lib/dicebear";

function client(): IdentityClient {
  return getProfileIdentityClient();
}

function resolveToken(accessToken?: string | null): string {
  if (!accessToken) {
    throw new IdentityApiError(
      401,
      "unauthorized",
      "Sign in required to load profile",
    );
  }
  return accessToken;
}

type ProfileAggregate = {
  me: MeProfile;
  interests: { topic_keys: string[] } | null;
  preferences: PreferencesDto | null;
  blocks: CursorList<BlockListItemDto> | null;
  sessions: CursorList<SessionItemDto> | null;
  avatarUrl: string | null;
};

async function fetchProfileAggregate(): Promise<ProfileAggregate> {
  const res = await fetch("/api/bff/profile", { headers: { Accept: "application/json" }, cache: "no-store" });
  if (!res.ok) {
    let code = "http_error";
    let message = "Profile unavailable";
    try {
      const b = (await res.json()) as { error?: string; message?: string };
      code = b.error ?? code;
      message = b.message ?? message;
    } catch {
      /* non-JSON */
    }
    throw new IdentityApiError(res.status, code, message);
  }
  return (await res.json()) as ProfileAggregate;
}

export async function loadProfileSnapshot(
  accessToken?: string | null,
): Promise<ProfileState> {
  const c = client();
  const t = resolveToken(accessToken);
  // One BFF request (GET /api/bff/profile) instead of six browser calls.
  const snap = await fetchProfileAggregate();
  const me = snap.me;
  const interests = snap.interests ?? { topic_keys: [] };
  const prefs = snap.preferences ?? (await c.getPreferences(t));
  const blocks = snap.blocks ?? { items: [] };
  const sessions = snap.sessions ?? { items: [] };
  const signedAvatarUrl = snap.avatarUrl;

  return {
    identity: meToIdentityView(me, interests.topic_keys, signedAvatarUrl),
    preferences: prefsDtoToView(prefs),
    blockedUsers: blocks.items.map((it) => blockListItemToView(it)),
    sessions: sessions.items.map(sessionItemToView),
  };
}

export async function saveIdentityFields(
  identity: Pick<
    ProfileIdentity,
    "displayName" | "handle" | "bio" | "locale" | "timezone" | "visibility"
  >,
  accessToken?: string | null,
): Promise<ProfileIdentity> {
  const c = client();
  const t = resolveToken(accessToken);
  await c.patchMe(t, identityPatchFromView(identity));
  const interests = await c.getInterests(t);
  const me = await c.getMe(t);
  return meToIdentityView(me, interests.topic_keys);
}

export async function saveAvatarDicebear(
  seed: string,
  style = DICEBEAR_STYLE,
  accessToken?: string | null,
): Promise<ProfileIdentity> {
  const c = client();
  const t = resolveToken(accessToken);
  await c.avatarDicebear(t, { style, seed });
  const interests = await c.getInterests(t);
  const me = await c.getMe(t);
  return meToIdentityView(me, interests.topic_keys);
}

/** Uploads the chosen image straight to storage with the presigned URL, then tells Identity it is done. */
export async function saveAvatarObject(
  file: File,
  accessToken?: string | null,
): Promise<ProfileIdentity> {
  const c = client();
  const t = resolveToken(accessToken);
  const contentType = file.type || "application/octet-stream";
  const intent = await c.avatarUploadIntent(t, contentType, file.size);
  const put = await fetch(intent.upload_url, {
    method: "PUT",
    headers: { "Content-Type": intent.content_type || contentType },
    body: file,
  });
  if (!put.ok) throw new IdentityApiError(502, "upload_failed", "Avatar upload failed");
  await c.avatarComplete(t, intent.object_key);
  const interests = await c.getInterests(t);
  const me = await c.getMe(t);
  return meToIdentityView(me, interests.topic_keys);
}

export async function saveInterests(
  topicKeys: TopicKey[],
  accessToken?: string | null,
): Promise<TopicKey[]> {
  const c = client();
  const out = await c.putInterests(resolveToken(accessToken), {
    topic_keys: topicKeys,
  });
  return out.topic_keys as TopicKey[];
}

export async function savePreferences(
  prefs: ProfilePreferences,
  accessToken?: string | null,
): Promise<ProfilePreferences> {
  const c = client();
  const out = await c.patchPreferences(
    resolveToken(accessToken),
    prefsViewToPatch(prefs),
  );
  return prefsDtoToView(out);
}

export async function blockUserRemote(
  blockedUserId: string,
  accessToken?: string | null,
) {
  await client().createBlock(resolveToken(accessToken), {
    blocked_user_id: blockedUserId,
  });
  return loadProfileSnapshot(accessToken);
}

export async function unblockUserRemote(
  blockedUserId: string,
  accessToken?: string | null,
) {
  await client().deleteBlock(resolveToken(accessToken), blockedUserId);
  return loadProfileSnapshot(accessToken);
}

export async function requestDeletionRemote(
  idempotencyKey: string,
  accessToken?: string | null,
) {
  const dto = await client().requestDeletion(
    resolveToken(accessToken),
    idempotencyKey,
  );
  const snap = await loadProfileSnapshot(accessToken);
  return { dto, snap };
}
