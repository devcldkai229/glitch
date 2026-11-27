"use client";

import Image from "next/image";
import { useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";

import { TopicPicker } from "@/components/community/topic-picker";
import { Button } from "@/components/ui/button";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { workspaceHydrateQueryKey } from "@/hooks/use-workspace-hydrate";
import { IdentityApiError } from "@/lib/api/errors";
import { getCommunityClient } from "@/lib/community/community-client";
import { communityTheme } from "@/lib/community/community-theme";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { useT } from "@/i18n/provider";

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
  const { accessToken, can } = useLiveCommunityGate();
  return (
    <LiveAppearance community={community} accessToken={accessToken} canManage={can("MANAGE_COMMUNITY")} />
  );
}

function LiveAppearance({
  community,
  accessToken,
  canManage,
}: {
  community: CommunityWorld;
  accessToken: string | undefined;
  canManage: boolean;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const headerQ = useQuery({
    queryKey: [...communityQueryKeys.workspace(community.id), "header"],
    queryFn: () => {
      if (!accessToken) throw new Error(t("common.sessionExpired"));
      return getCommunityClient().getHeader(accessToken, community.id);
    },
    enabled: Boolean(accessToken),
  });

  const [coverPreview, setCoverPreview] = useState<string | null>(null);
  const [iconPreview, setIconPreview] = useState<string | null>(null);
  const [pendingCover, setPendingCover] = useState<File | null>(null);
  const [pendingIcon, setPendingIcon] = useState<File | null>(null);
  // null = unchanged (show the server's topics).
  const [topicDraft, setTopicDraft] = useState<string[] | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const coverObj = useRef<string | null>(null);
  const iconObj = useRef<string | null>(null);

  useEffect(() => {
    return () => {
      if (coverObj.current) URL.revokeObjectURL(coverObj.current);
      if (iconObj.current) URL.revokeObjectURL(iconObj.current);
    };
  }, []);

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        {t("appearance.signIn")}
      </div>
    );
  }
  if (headerQ.isLoading || !headerQ.data) {
    return (
      <div className="flex min-h-[30vh] items-center justify-center text-sm text-glitch-muted">
        {t("appearance.loading")}
      </div>
    );
  }

  const header = headerQ.data;
  const readOnly = !canManage || header.state !== "ACTIVE";
  const savedTopics = header.topic_keys ?? [];
  const topics = topicDraft ?? savedTopics;
  const topicsChanged = topicDraft !== null && topicDraft.join() !== savedTopics.join();
  const coverUrl =
    coverPreview || community.coverImage || communityTheme(topics, community.name).artwork || "/topics/tech.webp";
  const iconUrl = iconPreview || community.iconImage || "";

  function onFile(kind: "cover" | "icon", file: File | undefined) {
    if (!file || readOnly) return;
    const url = URL.createObjectURL(file);
    if (kind === "cover") {
      if (coverObj.current) URL.revokeObjectURL(coverObj.current);
      coverObj.current = url;
      setCoverPreview(url);
      setPendingCover(file);
    } else {
      if (iconObj.current) URL.revokeObjectURL(iconObj.current);
      iconObj.current = url;
      setIconPreview(url);
      setPendingIcon(file);
    }
  }

  async function uploadOne(
    file: File,
    assetKind: "icon" | "banner",
  ): Promise<string> {
    const client = getCommunityClient();
    const presign = await client.requestUploadUrl(accessToken!, community.id, {
      asset_kind: assetKind,
      content_type: file.type || "application/octet-stream",
      size: file.size,
    });
    const put = await fetch(presign.upload_url, {
      method: presign.method || "PUT",
      headers: { "Content-Type": presign.content_type },
      body: file,
    });
    if (!put.ok) {
      throw new Error(`Upload failed (${put.status})`);
    }
    return presign.object_key;
  }

  async function onSave() {
    setBusy(true);
    setNotice(null);
    try {
      let iconKey: string | null | undefined;
      let bannerKey: string | null | undefined;
      if (pendingIcon) {
        iconKey = await uploadOne(pendingIcon, "icon");
      }
      if (pendingCover) {
        bannerKey = await uploadOne(pendingCover, "banner");
      }
      if (iconKey === undefined && bannerKey === undefined && !topicsChanged) {
        setNotice(t("appearance.pickOne"));
        return;
      }
      await getCommunityClient().patchCommunity(accessToken!, community.id, {
        version: header.version,
        icon_object_key: iconKey,
        banner_object_key: bannerKey,
        topic_keys: topicsChanged ? topics : undefined,
      });
      setPendingCover(null);
      setPendingIcon(null);
      setTopicDraft(null);
      void queryClient.invalidateQueries({ queryKey: communityQueryKeys.preview(community.slug) });
      setNotice(t("appearance.saved"));
      void queryClient.invalidateQueries({
        queryKey: workspaceHydrateQueryKey(community.slug),
      });
      void queryClient.invalidateQueries({
        queryKey: communityQueryKeys.workspace(community.id),
      });
      await headerQ.refetch();
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(
        e?.message ??
          (err instanceof Error ? err.message : t("appearance.failed")),
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto max-w-xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          {t("appearance.title")}
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">
          {t("appearance.subtitle")}
        </p>
      </div>

      {!canManage ? (
        <p className="text-sm text-glitch-muted">{t("appearance.noAccess")}</p>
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
        <span className="text-xs text-glitch-muted">{t("appearance.cover")}</span>
        <input
          type="file"
          accept="image/*"
          disabled={readOnly || busy}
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
          <span className="text-xs text-glitch-muted">{t("appearance.icon")}</span>
          <input
            type="file"
            accept="image/*"
            disabled={readOnly || busy}
            onChange={(e) => onFile("icon", e.target.files?.[0])}
            className="block w-full text-sm text-glitch-muted file:mr-3 file:rounded-md file:border-0 file:bg-glitch-surface file:px-3 file:py-1.5 file:text-glitch-text"
          />
        </label>
      </div>

      <section className="space-y-2">
        <h2 className="text-sm font-medium text-glitch-text">{t("topicPicker.label")}</h2>
        <TopicPicker value={topics} onChange={setTopicDraft} disabled={readOnly || busy} />
      </section>

      {canManage ? (
        <Button
          type="button"
          disabled={readOnly || busy}
          onClick={() => void onSave()}
        >
          {busy ? t("appearance.uploading") : t("appearance.save")}
        </Button>
      ) : null}
      {notice ? (
        <p className="text-xs text-glitch-muted" role="status">
          {notice}
        </p>
      ) : null}
    </div>
  );
}

