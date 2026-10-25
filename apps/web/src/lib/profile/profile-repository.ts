import type { ProfileDemoState } from "@/data/profile/types";
import type { IdentityClient } from "@/lib/api/identity-client";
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
  PROFILE_MOCK_TOKEN,
} from "@/lib/profile/profile-client";
import type { ProfileIdentity, ProfilePreferences } from "@/data/profile/types";
import type { TopicKey } from "@/data/onboarding/topics";
import { DICEBEAR_STYLE } from "@/lib/dicebear";

function client(): IdentityClient {
  return getProfileIdentityClient();
}

function token() {
  return PROFILE_MOCK_TOKEN;
}

export async function loadProfileSnapshot(): Promise<ProfileDemoState> {
  const c = client();
  const t = token();
  const [me, interests, prefs, blocks, sessions] = await Promise.all([
    c.getMe(t),
    c.getInterests(t),
    c.getPreferences(t),
    c.listBlocks(t),
    c.listSessions(t),
  ]);

  return {
    identity: meToIdentityView(me, interests.topic_keys),
    preferences: prefsDtoToView(prefs),
    blockedUsers: blocks.items.map((it) =>
      blockListItemToView(it, getBlockAvatarSeed(it.blocked_user_id)),
    ),
    sessions: sessions.items.map(sessionItemToView),
    deletionHistory: getFakeDeletionHistory().map((d) => ({
      id: d.id,
      state: d.state as ProfileDemoState["deletionHistory"][number]["state"],
      requestedAt: d.requested_at,
      scheduledFor: d.scheduled_for ?? null,
    })),
  };
}

export async function saveIdentityFields(
  identity: Pick<
    ProfileIdentity,
    "displayName" | "handle" | "bio" | "locale" | "timezone"
  >,
): Promise<ProfileIdentity> {
  const c = client();
  const t = token();
  await c.patchMe(t, identityPatchFromView(identity));
  const interests = await c.getInterests(t);
  const me = await c.getMe(t);
  return meToIdentityView(me, interests.topic_keys);
}

export async function saveAvatarDicebear(
  seed: string,
  style = DICEBEAR_STYLE,
): Promise<ProfileIdentity> {
  const c = client();
  const t = token();
  await c.avatarDicebear(t, { style, seed });
  const interests = await c.getInterests(t);
  const me = await c.getMe(t);
  return meToIdentityView(me, interests.topic_keys);
}

export async function saveAvatarObject(
  previewUrl: string,
): Promise<ProfileIdentity> {
  const c = client();
  const t = token();
  const intent = await c.avatarUploadIntent(t, "image/png", 1024);
  registerFakeObjectPreview(intent.object_key, previewUrl);
  await c.avatarComplete(t, intent.object_key);
  const interests = await c.getInterests(t);
  const me = await c.getMe(t);
  return meToIdentityView(me, interests.topic_keys);
}

export async function saveInterests(
  topicKeys: TopicKey[],
): Promise<TopicKey[]> {
  const c = client();
  const out = await c.putInterests(token(), { topic_keys: topicKeys });
  return out.topic_keys as TopicKey[];
}

export async function savePreferences(
  prefs: ProfilePreferences,
): Promise<ProfilePreferences> {
  const c = client();
  const out = await c.patchPreferences(token(), prefsViewToPatch(prefs));
  return prefsDtoToView(out);
}

export async function blockUserRemote(blockedUserId: string) {
  await client().createBlock(token(), { blocked_user_id: blockedUserId });
  return loadProfileSnapshot();
}

export async function unblockUserRemote(blockedUserId: string) {
  await client().deleteBlock(token(), blockedUserId);
  return loadProfileSnapshot();
}

export async function requestDeletionRemote(idempotencyKey: string) {
  const dto = await client().requestDeletion(token(), idempotencyKey);
  const snap = await loadProfileSnapshot();
  return { dto, snap };
}

export function resetProfileMockBackend() {
  resetFakeIdentityDb();
}
