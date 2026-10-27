"use client";

import Image from "next/image";
import { useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import type { CommunityWorld } from "@/data/community/types";
import { draftFromMeta } from "@/lib/community/admin-settings";
import { canManageCommunity } from "@/lib/community/permissions";
import { actorLabelForPersona } from "@/lib/community/persona-actor";
import { useCommunityAdminStore } from "@/stores/community-admin-store";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function CommunityAppearanceEditor({
  community,
}: {
  community: CommunityWorld;
}) {
  return (
    <CommunityAppearanceEditorInner key={community.id} community={community} />
  );
}

function CommunityAppearanceEditorInner({
  community,
}: {
  community: CommunityWorld;
}) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensure = useCommunityAdminStore((s) => s.ensureBundle);
  const saveSettings = useCommunityAdminStore((s) => s.saveSettings);
  const meta = useCommunityAdminStore(
    (s) => s.bundles[community.id]?.meta ?? ensure(community.id).meta,
  );
  const peopleEnsure = useCommunityPeopleStore((s) => s.ensureBundle);
  const members = useCommunityPeopleStore(
    (s) => s.bundles[community.id]?.members ?? peopleEnsure(community.id).members,
  );

  const [coverUrl, setCoverUrl] = useState(meta.coverImage);
  const [iconUrl, setIconUrl] = useState(meta.iconImage ?? "");
  const coverObj = useRef<string | null>(null);
  const iconObj = useRef<string | null>(null);

  useEffect(() => {
    return () => {
      if (coverObj.current) URL.revokeObjectURL(coverObj.current);
      if (iconObj.current) URL.revokeObjectURL(iconObj.current);
    };
  }, []);

  const allowed = canManageCommunity(persona) || persona === "owner";
  const readOnly = !allowed || meta.lifecycleState !== "ACTIVE";

  function onFile(
    kind: "cover" | "icon",
    file: File | undefined,
  ) {
    if (!file || readOnly) return;
    const url = URL.createObjectURL(file);
    if (kind === "cover") {
      if (coverObj.current) URL.revokeObjectURL(coverObj.current);
      coverObj.current = url;
      setCoverUrl(url);
    } else {
      if (iconObj.current) URL.revokeObjectURL(iconObj.current);
      iconObj.current = url;
      setIconUrl(url);
    }
  }

  function onSave() {
    const draft = {
      ...draftFromMeta(meta),
      coverImage: coverUrl,
      iconImage: iconUrl || undefined,
    };
    const label = actorLabelForPersona(persona, members, meta.ownerUserId);
    saveSettings(community.id, draft, label);
  }

  return (
    <div className="mx-auto max-w-xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          Appearance
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">
          Local Object URL preview only — no S3 upload.
        </p>
      </div>

      {!allowed ? (
        <p className="text-sm text-glitch-muted">Requires MANAGE_COMMUNITY.</p>
      ) : null}

      <div className="relative aspect-[2.4/1] overflow-hidden rounded-xl border border-glitch-border">
        <Image
          src={coverUrl}
          alt=""
          fill
          unoptimized={coverUrl.startsWith("blob:")}
          className="object-cover"
          sizes="640px"
        />
      </div>
      <label className="block space-y-1.5">
        <span className="text-xs text-glitch-muted">Cover image</span>
        <input
          type="file"
          accept="image/*"
          disabled={readOnly}
          onChange={(e) => onFile("cover", e.target.files?.[0])}
          className="block w-full text-sm text-glitch-muted file:mr-3 file:rounded-md file:border-0 file:bg-glitch-surface file:px-3 file:py-1.5 file:text-glitch-text"
        />
      </label>

      <div className="flex items-center gap-4">
        <div className="relative size-16 overflow-hidden rounded-xl border border-glitch-border bg-glitch-surface">
          {iconUrl ? (
            <Image
              src={iconUrl}
              alt=""
              fill
              unoptimized={iconUrl.startsWith("blob:")}
              className="object-cover"
              sizes="64px"
            />
          ) : (
            <span className="flex size-full items-center justify-center font-display text-lg text-glitch-muted">
              {community.lettermark}
            </span>
          )}
        </div>
        <label className="block flex-1 space-y-1.5">
          <span className="text-xs text-glitch-muted">Icon</span>
          <input
            type="file"
            accept="image/*"
            disabled={readOnly}
            onChange={(e) => onFile("icon", e.target.files?.[0])}
            className="block w-full text-sm text-glitch-muted file:mr-3 file:rounded-md file:border-0 file:bg-glitch-surface file:px-3 file:py-1.5 file:text-glitch-text"
          />
        </label>
      </div>

      {allowed ? (
        <Button type="button" disabled={readOnly} onClick={onSave}>
          Save appearance
        </Button>
      ) : null}
    </div>
  );
}
