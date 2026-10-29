import type {
  AvatarAccessResponse,
  AvatarUploadIntentResponse,
  BlockDto,
  BlockListItemDto,
  CreateBlockBody,
  CursorList,
  DeletionRequestDto,
  DiceBearBody,
  InterestsPutBody,
  InterestsPutResponse,
  MeProfile,
  PatchMeBody,
  PatchPreferencesBody,
  PreferencesDto,
  SessionItemDto,
} from "@/lib/api/identity-types";

/**
 * Transport-agnostic Identity surface used by Profile (fake) and
 * live axios wrappers (onboarding / future Profile).
 * Token is unused by the in-process fake.
 */
export type IdentityClient = {
  getMe(accessToken: string): Promise<MeProfile>;
  patchMe(accessToken: string, body: PatchMeBody): Promise<MeProfile>;
  getPreferences(accessToken: string): Promise<PreferencesDto>;
  patchPreferences(
    accessToken: string,
    body: PatchPreferencesBody,
  ): Promise<PreferencesDto>;
  getInterests(accessToken: string): Promise<InterestsPutResponse>;
  putInterests(
    accessToken: string,
    body: InterestsPutBody,
  ): Promise<InterestsPutResponse>;
  listBlocks(
    accessToken: string,
    opts?: { limit?: number; cursor?: string },
  ): Promise<CursorList<BlockListItemDto>>;
  createBlock(accessToken: string, body: CreateBlockBody): Promise<BlockDto>;
  deleteBlock(accessToken: string, blockedUserId: string): Promise<void>;
  listSessions(
    accessToken: string,
    opts?: { limit?: number; cursor?: string },
  ): Promise<CursorList<SessionItemDto>>;
  requestDeletion(
    accessToken: string,
    idempotencyKey: string,
  ): Promise<DeletionRequestDto>;
  avatarUploadIntent(
    accessToken: string,
    contentType: string,
    size: number,
  ): Promise<AvatarUploadIntentResponse>;
  avatarComplete(accessToken: string, objectKey: string): Promise<MeProfile>;
  avatarDicebear(accessToken: string, body: DiceBearBody): Promise<MeProfile>;
  avatarAccess(accessToken: string): Promise<AvatarAccessResponse>;
};
