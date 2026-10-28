"use client";

import { useState } from "react";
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
import { IdentityApiError } from "@/lib/api/errors";
import {
  draftFromMeta,
  isSettingsDirty,
  isStaleVersion,
  validateSettingsDraft,
} from "@/lib/community/admin-settings";
import { getCommunityClient } from "@/lib/community/community-client";
import {
  communityHeaderToAdminMeta,
  patchCommunityBodyFromDraft,
} from "@/lib/community/mappers";
import { canManageCommunity } from "@/lib/community/permissions";
import { actorLabelForPersona } from "@/lib/community/persona-actor";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { useCommunityAdminStore } from "@/stores/community-admin-store";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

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
  const { live, accessToken, can } = useLiveCommunityGate();
  if (live) {
    return (
      <LiveGeneralSettings community={community} accessToken={accessToken} canManage={can("MANAGE_COMMUNITY")} />
    );
  }
  return <FixtureGeneralSettings community={community} />;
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
  const queryClient = useQueryClient();
  const headerQ = useQuery({
    queryKey: [...communityQueryKeys.workspace(community.id), "header"],
    queryFn: () => {
      if (!accessToken) throw new Error("Sign in required");
      return getCommunityClient().getHeader(accessToken, community.id);
    },
    enabled: Boolean(accessToken),
  });

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        Sign in to edit community settings.
      </div>
    );
  }
  if (headerQ.isLoading) {
    return (
      <div className="flex min-h-[30vh] items-center justify-center text-sm text-glitch-muted">
        Loading settings…
      </div>
    );
  }
  if (headerQ.isError || !headerQ.data) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        {headerQ.error instanceof Error ? headerQ.error.message : "Failed to load."}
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
      setNotice("Settings saved.");
      void queryClient.invalidateQueries({
        queryKey: workspaceHydrateQueryKey(community.slug),
      });
      void queryClient.invalidateQueries({
        queryKey: communityQueryKeys.workspace(community.id),
      });
      onHeaderRefresh();
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(e?.message ?? "Save failed.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto max-w-xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          General
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">
          Live PATCH #4 (rules omitted). Version {meta.version}.
        </p>
      </div>

      {!allowed ? (
        <p className="rounded-lg border border-glitch-border/70 bg-glitch-surface/40 px-3 py-2 text-sm text-glitch-muted">
          Requires MANAGE_COMMUNITY from #15.
        </p>
      ) : null}

      {stale ? (
        <div className="rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm text-amber-100">
          Stale version — reload draft from server.
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="ml-2 h-7"
            onClick={() => setDraft(draftFromMeta(meta))}
          >
            Reload draft
          </Button>
        </div>
      ) : null}

      <label className="block space-y-1.5">
        <span className="text-xs font-medium text-glitch-muted">Name</span>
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
        <span className="text-xs font-medium text-glitch-muted">Slug (read-only live)</span>
        <Input
          value={draft.slug}
          disabled
          className="border-glitch-border bg-glitch-bg font-mono text-sm"
        />
      </label>

      <label className="block space-y-1.5">
        <span className="text-xs font-medium text-glitch-muted">Description</span>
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
          <span className="text-xs font-medium text-glitch-muted">Visibility</span>
          <select
            value={draft.visibility}
            disabled={readOnly}
            onChange={(e) =>
              patch("visibility", e.target.value as CommunityVisibility)
            }
            className="w-full rounded-lg border border-glitch-border bg-glitch-bg px-3 py-2 text-sm"
          >
            <option value="PUBLIC">PUBLIC</option>
            <option value="PRIVATE">PRIVATE</option>
          </select>
        </label>
        <label className="block space-y-1.5">
          <span className="text-xs font-medium text-glitch-muted">Join policy</span>
          <select
            value={draft.joinPolicy}
            disabled={readOnly}
            onChange={(e) => patch("joinPolicy", e.target.value as JoinPolicy)}
            className="w-full rounded-lg border border-glitch-border bg-glitch-bg px-3 py-2 text-sm"
          >
            <option value="OPEN">OPEN</option>
            <option value="APPROVAL">APPROVAL</option>
            <option value="INVITE_ONLY">INVITE_ONLY</option>
          </select>
        </label>
      </div>

      {dirty && allowed ? (
        <div className="sticky bottom-4 flex flex-wrap items-center gap-2 rounded-xl border border-glitch-accent/40 bg-glitch-bg/95 px-3 py-2 shadow-lg backdrop-blur">
          <span className="text-xs text-glitch-muted">Unsaved changes</span>
          <Button
            type="button"
            size="sm"
            disabled={readOnly || !validation.ok || busy}
            onClick={() => void onSave()}
          >
            {busy ? "Saving…" : "Save"}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={() => setDraft(draftFromMeta(meta))}
          >
            Cancel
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

function FixtureGeneralSettings({ community }: { community: CommunityWorld }) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensure = useCommunityAdminStore((s) => s.ensureBundle);
  const saveSettings = useCommunityAdminStore((s) => s.saveSettings);
  const bumpVersion = useCommunityAdminStore((s) => s.bumpVersionForStaleDemo);
  const notice = useCommunityAdminStore((s) => s.lastNotice);
  const meta = useCommunityAdminStore(
    (s) => s.bundles[community.id]?.meta ?? ensure(community.id).meta,
  );
  const peopleEnsure = useCommunityPeopleStore((s) => s.ensureBundle);
  const members = useCommunityPeopleStore(
    (s) => s.bundles[community.id]?.members ?? peopleEnsure(community.id).members,
  );

  const [draft, setDraft] = useState<CommunitySettingsDraft>(() =>
    draftFromMeta(meta),
  );

  const allowed = canManageCommunity(persona) || persona === "owner";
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

  function onSave() {
    const label = actorLabelForPersona(persona, members, meta.ownerUserId);
    const res = saveSettings(community.id, draft, label);
    if (res.ok) {
      const fresh = useCommunityAdminStore.getState().ensureBundle(community.id);
      setDraft(draftFromMeta(fresh.meta));
    }
  }

  function onCancel() {
    setDraft(draftFromMeta(meta));
  }

  return (
    <div className="mx-auto max-w-xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          General
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">
          Name, slug, visibility — local draft. Version {meta.version}.
        </p>
      </div>

      {!allowed ? (
        <p className="rounded-lg border border-glitch-border/70 bg-glitch-surface/40 px-3 py-2 text-sm text-glitch-muted">
          Requires MANAGE_COMMUNITY. Switch persona to Owner to edit.
        </p>
      ) : null}

      {stale ? (
        <div className="rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm text-amber-100">
          Stale version — snapshot changed. Cancel to reload, or demo bump
          already applied.
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="ml-2 h-7"
            onClick={() => setDraft(draftFromMeta(meta))}
          >
            Reload draft
          </Button>
        </div>
      ) : null}

      <label className="block space-y-1.5">
        <span className="text-xs font-medium text-glitch-muted">Name</span>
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
        <span className="text-xs font-medium text-glitch-muted">Slug</span>
        <Input
          value={draft.slug}
          disabled={readOnly}
          onChange={(e) => patch("slug", e.target.value)}
          className="border-glitch-border bg-glitch-bg font-mono text-sm"
        />
        {validation.slugError ? (
          <span className="text-xs text-red-300">{validation.slugError}</span>
        ) : null}
      </label>

      <label className="block space-y-1.5">
        <span className="text-xs font-medium text-glitch-muted">Description</span>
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
          <span className="text-xs font-medium text-glitch-muted">Visibility</span>
          <select
            value={draft.visibility}
            disabled={readOnly}
            onChange={(e) =>
              patch("visibility", e.target.value as CommunityVisibility)
            }
            className="w-full rounded-lg border border-glitch-border bg-glitch-bg px-3 py-2 text-sm"
          >
            <option value="PUBLIC">PUBLIC</option>
            <option value="PRIVATE">PRIVATE</option>
          </select>
        </label>
        <label className="block space-y-1.5">
          <span className="text-xs font-medium text-glitch-muted">Join policy</span>
          <select
            value={draft.joinPolicy}
            disabled={readOnly}
            onChange={(e) => patch("joinPolicy", e.target.value as JoinPolicy)}
            className="w-full rounded-lg border border-glitch-border bg-glitch-bg px-3 py-2 text-sm"
          >
            <option value="OPEN">OPEN</option>
            <option value="APPROVAL">APPROVAL</option>
            <option value="INVITE_ONLY">INVITE_ONLY</option>
          </select>
        </label>
      </div>

      {dirty && allowed ? (
        <div className="sticky bottom-4 flex flex-wrap items-center gap-2 rounded-xl border border-glitch-accent/40 bg-glitch-bg/95 px-3 py-2 shadow-lg backdrop-blur">
          <span className="text-xs text-glitch-muted">Unsaved changes</span>
          <Button type="button" size="sm" disabled={readOnly || !validation.ok} onClick={onSave}>
            Save
          </Button>
          <Button type="button" size="sm" variant="ghost" onClick={onCancel}>
            Cancel
          </Button>
        </div>
      ) : null}

      {allowed ? (
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="text-xs"
          onClick={() => bumpVersion(community.id)}
        >
          Demo: bump version (stale conflict)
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
