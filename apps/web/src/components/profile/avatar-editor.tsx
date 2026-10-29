"use client";

import { useCallback } from "react";

import { AvatarUploader } from "@/components/onboarding/avatar-uploader";
import { DiceBearAvatarPicker } from "@/components/onboarding/dicebear-avatar-picker";
import { DICEBEAR_STYLE, dicebearPreviewUrl } from "@/lib/dicebear";
import type { ProfileAvatar } from "@/data/profile/types";
import { useProfileDemoStore } from "@/stores/profile-demo-store";

export function AvatarEditor() {
  const avatar = useProfileDemoStore((s) => s.draft.identity.avatar);
  const setAvatarDraft = useProfileDemoStore((s) => s.setAvatarDraft);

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
    (_file: File, previewUrl: string) => {
      setAvatarDraft({
        kind: "OBJECT",
        previewUrl,
        objectUrl: previewUrl,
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
          alt="Avatar preview"
          className="size-20 rounded-full object-cover ring-2 ring-glitch-border"
        />
        <div>
          <p className="text-sm font-medium text-glitch-text">Your avatar</p>
          <p className="text-xs text-glitch-muted">
            Local preview only — nothing is uploaded to GLITCH in this demo.
          </p>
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
