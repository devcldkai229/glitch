"use client";

import { useState } from "react";

import { useLanguageName } from "@/components/discovery/discover-hub";
import { PRIMARY_LANGUAGES } from "@/lib/discovery/shape";
import { useQuery, useQueryClient } from "@tanstack/react-query";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type {
  CommunityWorld,
  CommunitySettingsDraft,
  JoinPolicy,
  CommunityVisibility,
} from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { workspaceHydrateQueryKey } from "@/hooks/use-workspace-hydrate";
import { draftFromMeta, isSettingsDirty, isStaleVersion, validateSettingsDraft } from "@/lib/community/admin-settings";
import { getCommunityClient } from "@/lib/community/community-client";
import { communityHeaderToAdminMeta, patchCommunityBodyFromDraft } from "@/lib/community/mappers";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { useT } from "@/i18n/provider";

export function GeneralSettingsForm({
  community,
}: {
  community: CommunityWorld;
}) {
  return <GeneralSettingsFormInner key={community.id} community={community} />;
}

function GeneralSettingsFormInner({
  community,
}: {
  community: CommunityWorld;
}) {
  const { accessToken, can } = useLiveCommunityGate();
  return (
    <LiveGeneralSettings community={community} accessToken={accessToken} canManage={can("MANAGE_COMMUNITY")} />
  );
}

function LiveGeneralSettings({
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

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        {t("general.signIn")}
      </div>
    );
  }
  if (headerQ.isLoading) {
    return (
      <div className="flex min-h-[30vh] items-center justify-center text-sm text-glitch-muted">
        {t("general.loading")}
      </div>
    );
  }
  if (headerQ.isError || !headerQ.data) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        {headerQ.error instanceof Error ? headerQ.error.message : t("general.loadFailed")}
      </div>
    );
  }

  const meta = communityHeaderToAdminMeta(headerQ.data, {
    coverImage: community.coverImage,
    iconImage: community.iconImage,
  });

  return (
    <LiveGeneralSettingsEditor
      key={`${meta.communityId}:${meta.version}`}
      community={community}
      accessToken={accessToken}
      canManage={canManage}
      meta={meta}
      queryClient={queryClient}
      onHeaderRefresh={() => void headerQ.refetch()}
    />
  );
}

function LiveGeneralSettingsEditor({
  community,
  accessToken,
  canManage,
  meta,
  queryClient,
  onHeaderRefresh,
}: {
  community: CommunityWorld;
  accessToken: string;
  canManage: boolean;
  meta: ReturnType<typeof communityHeaderToAdminMeta>;
  queryClient: ReturnType<typeof useQueryClient>;
  onHeaderRefresh: () => void;
}) {
  const t = useT();
  const langName = useLanguageName();
  const [draft, setDraft] = useState<CommunitySettingsDraft>(() =>
    draftFromMeta(meta),
  );
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const allowed = canManage;
  const dirty = isSettingsDirty(draft, meta);
  const stale = isStaleVersion(draft, meta);
  const validation = validateSettingsDraft(draft);
  const readOnly = !allowed || meta.lifecycleState !== "ACTIVE";

  function patch<K extends keyof CommunitySettingsDraft>(
    key: K,
    value: CommunitySettingsDraft[K],
  ) {
    setDraft((d) => ({ ...d, [key]: value }));
  }

  async function onSave() {
    setBusy(true);
    setNotice(null);
    try {
      const updated = await getCommunityClient().patchCommunity(
        accessToken,
        community.id,
        patchCommunityBodyFromDraft(draft),
      );
      const next = communityHeaderToAdminMeta(updated, {
        coverImage: community.coverImage,
        iconImage: community.iconImage,
      });
      setDraft(draftFromMeta(next));
      setNotice(t("general.saved"));
      void queryClient.invalidateQueries({
        queryKey: workspaceHydrateQueryKey(community.slug),
      });
      void queryClient.invalidateQueries({
        queryKey: communityQueryKeys.workspace(community.id),
      });
      onHeaderRefresh();
    } catch {
      setNotice(t("general.saveFailed"));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto max-w-xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          {t("general.title")}
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">
          {t("general.subtitle")}
        </p>
      </div>

      {!allowed ? (
        <p className="rounded-lg border border-glitch-border/70 bg-glitch-surface/40 px-3 py-2 text-sm text-glitch-muted">
          {t("general.noAccess")}
        </p>
      ) : null}

      {stale ? (
        <div className="rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm text-amber-100">
          {t("general.stale")}
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="ml-2 h-7"
            onClick={() => setDraft(draftFromMeta(meta))}
          >
            {t("general.reload")}
          </Button>
        </div>
      ) : null}

      <label className="block space-y-1.5">
        <span className="text-xs font-medium text-glitch-muted">{t("general.name")}</span>
        <Input
          value={draft.name}
          disabled={readOnly}
          onChange={(e) => patch("name", e.target.value)}
          className="border-glitch-border bg-glitch-bg"
        />
        {validation.nameError ? (
          <span className="text-xs text-red-300">{validation.nameError}</span>
        ) : null}
      </label>

      <label className="block space-y-1.5">
        <span className="text-xs font-medium text-glitch-muted">{t("general.slug")}</span>
        <Input
          value={draft.slug}
          disabled
          className="border-glitch-border bg-glitch-bg font-mono text-sm"
        />
      </label>

      <label className="block space-y-1.5">
        <span className="text-xs font-medium text-glitch-muted">{t("general.description")}</span>
        <textarea
          value={draft.description}
          disabled={readOnly}
          rows={4}
          onChange={(e) => patch("description", e.target.value)}
          className="w-full rounded-lg border border-glitch-border bg-glitch-bg px-3 py-2 text-sm text-glitch-text"
        />
      </label>

      <div className="grid gap-4 sm:grid-cols-2">
        <label className="block space-y-1.5">
          <span className="text-xs font-medium text-glitch-muted">{t("general.visibility")}</span>
          <select
            value={draft.visibility}
            disabled={readOnly}
            onChange={(e) =>
              patch("visibility", e.target.value as CommunityVisibility)
            }
            className="w-full rounded-lg border border-glitch-border bg-glitch-bg px-3 py-2 text-sm"
          >
            <option value="PUBLIC">{t("communityPage.visibility.PUBLIC")}</option>
            <option value="PRIVATE">{t("communityPage.visibility.PRIVATE")}</option>
          </select>
        </label>
        <label className="block space-y-1.5">
          <span className="text-xs font-medium text-glitch-muted">{t("general.joinPolicy")}</span>
          <select
            value={draft.joinPolicy}
            disabled={readOnly}
            onChange={(e) => patch("joinPolicy", e.target.value as JoinPolicy)}
            className="w-full rounded-lg border border-glitch-border bg-glitch-bg px-3 py-2 text-sm"
          >
            <option value="OPEN">{t("communityPage.policy.OPEN")}</option>
            <option value="APPROVAL">{t("communityPage.policy.APPROVAL")}</option>
            <option value="INVITE_ONLY">{t("communityPage.policy.INVITE_ONLY")}</option>
          </select>
        </label>
        <label className="block space-y-1.5 sm:col-span-2">
          <span className="text-xs font-medium text-glitch-muted">{t("discovery.languageLabel")}</span>
          <select
            value={draft.primaryLanguage}
            disabled={readOnly}
            onChange={(e) => patch("primaryLanguage", e.target.value)}
            aria-describedby="general-language-hint"
            className="w-full rounded-lg border border-glitch-border bg-glitch-bg px-3 py-2 text-sm sm:max-w-xs"
          >
            <option value="">{t("discovery.languageNone")}</option>
            {PRIMARY_LANGUAGES.map((code) => (
              <option key={code} value={code}>
                {langName(code)}
              </option>
            ))}
          </select>
          <span id="general-language-hint" className="block text-xs text-glitch-muted">{t("discovery.languageHint")}</span>
        </label>
      </div>

      {dirty && allowed ? (
        <div className="sticky bottom-4 flex flex-wrap items-center gap-2 rounded-xl border border-glitch-accent/40 bg-glitch-bg/95 px-3 py-2 shadow-lg backdrop-blur">
          <span className="text-xs text-glitch-muted">{t("general.unsaved")}</span>
          <Button
            type="button"
            size="sm"
            disabled={readOnly || !validation.ok || busy}
            onClick={() => void onSave()}
          >
            {busy ? t("general.saving") : t("general.save")}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={() => setDraft(draftFromMeta(meta))}
          >
            {t("general.cancel")}
          </Button>
        </div>
      ) : null}

      {notice ? (
        <p className="text-xs text-glitch-muted" role="status">
          {notice}
        </p>
      ) : null}
    </div>
  );
}

