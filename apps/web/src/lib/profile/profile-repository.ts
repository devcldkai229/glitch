import type { ProfileDemoState } from "@/data/profile/types";
import type { IdentityClient } from "@/lib/api/identity-client";
import { IdentityApiError } from "@/lib/api/errors";
import {
  getBlockAvatarSeed,
  getFakeDeletionHistory,
  registerFakeObjectPreview,
  resetFakeIdentityDb,
} from "@/lib/api/fake-identity-client";
import {
  blockListItemToView,
  identityPatchFromView,
  meToIdentityView,
  prefsDtoToView,
  prefsViewToPatch,
  sessionItemToView,
} from "@/lib/profile/mappers";
import {
  getProfileIdentityClient,
  isProfileLive,
  PROFILE_MOCK_TOKEN,
} from "@/lib/profile/profile-client";
import type { ProfileIdentity, ProfilePreferences } from "@/data/profile/types";
import type { TopicKey } from "@/data/onboarding/topics";
import { DICEBEAR_STYLE } from "@/lib/dicebear";

function client(): IdentityClient {
  return getProfileIdentityClient();
}

function resolveToken(accessToken?: string | null): string {
  if (!isProfileLive()) return PROFILE_MOCK_TOKEN;
  if (!accessToken) {
    throw new IdentityApiError(
      401,
      "unauthorized",
      "Sign in required to load profile",
    );
  }
  return accessToken;
}

export async function loadProfileSnapshot(
  accessToken?: string | null,
): Promise<ProfileDemoState> {
  const c = client();
  const t = resolveToken(accessToken);
  const [me, interests, prefs, blocks, sessions] = await Promise.all([
    c.getMe(t),
    c.getInterests(t),
    c.getPreferences(t),
    c.listBlocks(t),
    c.listSessions(t),
  ]);

  let signedAvatarUrl: string | null = null;
  if (isProfileLive() && me.avatar_kind === "OBJECT" && me.avatar_object_key) {
    try {
      const access = await c.avatarAccess(t);
      signedAvatarUrl = access.url;
    } catch {
      signedAvatarUrl = null;
    }
  }

  let deletionHistory: ProfileDemoState["deletionHistory"] = [];
  if (!isProfileLive()) {
    deletionHistory = getFakeDeletionHistory().map((d) => ({
      id: d.id,
      state: d.state as ProfileDemoState["deletionHistory"][number]["state"],
      requestedAt: d.requested_at,
      scheduledFor: d.scheduled_for ?? null,
    }));
  }

  return {
    identity: meToIdentityView(me, interests.topic_keys, signedAvatarUrl),
    preferences: prefsDtoToView(prefs),
    blockedUsers: blocks.items.map((it) =>
      blockListItemToView(it, getBlockAvatarSeed(it.blocked_user_id)),
    ),
    sessions: sessions.items.map(sessionItemToView),
    deletionHistory,
  };
}

export async function saveIdentityFields(
  identity: Pick<
    ProfileIdentity,
    "displayName" | "handle" | "bio" | "locale" | "timezone"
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

export async function saveAvatarObject(
  previewUrl: string,
  accessToken?: string | null,
): Promise<ProfileIdentity> {
  const c = client();
  const t = resolveToken(accessToken);
  const intent = await c.avatarUploadIntent(t, "image/png", 1024);
  if (!isProfileLive()) {
    registerFakeObjectPreview(intent.object_key, previewUrl);
  }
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

export function resetProfileMockBackend() {
  resetFakeIdentityDb();
}
