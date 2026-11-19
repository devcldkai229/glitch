import { getSession } from "next-auth/react";

import {
  avatarComplete,
  avatarUploadIntent,
  completeOnboarding,
  getMe,
  patchMe,
  putInterests,
  uploadFileToPresignedUrl,
  type MeProfile,
} from "@/lib/api/identity";
import { normalizeApiError } from "@/lib/api/errors";
import type { SelectedAvatar } from "@/stores/onboarding-store";
import { sessionCredential } from "@/lib/bff/session-shape";

export type CompleteOnboardingInput = {
  displayName: string;
  username: string;
  avatar: SelectedAvatar;
  topicKeys: string[];
};

/**
 * Orchestrates avatar upload (if any), profile PATCH, interests PUT, and completion.
 * Partial failures do not mark onboarding complete.
 */
export async function runCompleteOnboarding(
  input: CompleteOnboardingInput,
): Promise<MeProfile> {
  const session = await getSession();
  const token = sessionCredential(session);
  if (!token) {
    throw normalizeApiError(
      new Error("Session expired — sign in again to finish onboarding."),
    );
  }

  // 1) Custom avatar → LocalStack via presigned PUT (only on confirm).
  if (input.avatar.type === "upload") {
    const file = input.avatar.file;
    if (!file) {
      throw normalizeApiError(
        new Error("Custom avatar file is missing — reselect the image."),
      );
    }
    const contentType = file.type || "image/jpeg";
    const intent = await avatarUploadIntent(token, contentType, file.size);
    await uploadFileToPresignedUrl(intent.upload_url, file, contentType);
    await avatarComplete(token, intent.object_key);
  }

  // 2) Profile fields (+ DiceBear when not upload).
  const patchBody: {
    display_name: string;
    handle: string;
    avatar_kind?: string;
    avatar_style?: string;
    avatar_seed?: string;
  } = {
    display_name: input.displayName.trim(),
    handle: input.username.trim().toLowerCase(),
  };
  if (input.avatar.type === "dicebear") {
    patchBody.avatar_kind = "DICEBEAR";
    patchBody.avatar_style = input.avatar.style;
    patchBody.avatar_seed = input.avatar.seed;
  }
  await patchMe(token, patchBody);

  // 3) Explicit interests (atomic replace).
  await putInterests(token, input.topicKeys);

  // 4) Mark complete (idempotent).
  await completeOnboarding(token);

  // 5) Fresh read-back.
  return getMe(token);
}
