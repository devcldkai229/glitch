"use client";

import { useCallback } from "react";

import { AvatarUploader } from "@/components/onboarding/avatar-uploader";
import { DiceBearAvatarPicker } from "@/components/onboarding/dicebear-avatar-picker";
import { DICEBEAR_STYLE, dicebearPreviewUrl } from "@/lib/dicebear";
import type { ProfileAvatar } from "@/lib/profile/types";
import { useT } from "@/i18n/provider";
import { useProfileStore } from "@/stores/profile-store";

export function AvatarEditor() {
  const t = useT();
  const avatar = useProfileStore((s) => s.draft.identity.avatar);
  const setAvatarDraft = useProfileStore((s) => s.setAvatarDraft);

  const onDicebear = useCallback(
    (seed: string, previewUrl: string) => {
      setAvatarDraft({
        kind: "DICEBEAR",
        style: DICEBEAR_STYLE,
        seed,
        previewUrl,
      });
    },
    [setAvatarDraft],
  );

  const onUpload = useCallback(
    (file: File, previewUrl: string) => {
      setAvatarDraft({
        kind: "OBJECT",
        previewUrl,
        objectUrl: previewUrl,
        file,
      });
    },
    [setAvatarDraft],
  );

  const onClearUpload = useCallback(() => {
    const seed = avatar.kind === "DICEBEAR" ? avatar.seed : "nexus";
    setAvatarDraft({
      kind: "DICEBEAR",
      style: DICEBEAR_STYLE,
      seed,
      previewUrl: dicebearPreviewUrl(seed),
    });
  }, [avatar, setAvatarDraft]);

  const selectedSeed = avatar.kind === "DICEBEAR" ? avatar.seed : null;

  return (
    <div className="space-y-6">
      <div className="flex items-center gap-4">
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={avatar.previewUrl}
          alt={t("profileEdit.avatarAlt")}
          className="size-20 rounded-full object-cover ring-2 ring-glitch-border"
        />
        <div>
          <p className="text-sm font-medium text-glitch-text">{t("profileEdit.yourAvatar")}</p>
          <p className="text-xs text-glitch-muted">{t("profileEdit.avatarHint")}</p>
        </div>
      </div>

      <AvatarUploader
        onFile={onUpload}
        onClear={onClearUpload}
        hasUpload={avatar.kind === "OBJECT"}
      />

      <DiceBearAvatarPicker selectedSeed={selectedSeed} onSelect={onDicebear} />
    </div>
  );
}

export type { ProfileAvatar };
