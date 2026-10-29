"use client";

import { useState, type Dispatch, type SetStateAction } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { GripVertical, Plus, Trash2 } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { workspaceHydrateQueryKey } from "@/hooks/use-workspace-hydrate";
import { IdentityApiError } from "@/lib/api/errors";
import { draftFromMeta } from "@/lib/community/admin-settings";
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

export function CommunityRulesEditor({
  community,
}: {
  community: CommunityWorld;
}) {
  const { live, accessToken, can } = useLiveCommunityGate();
  if (live) {
    return (
      <LiveRulesEditor
        community={community}
        accessToken={accessToken}
        canManage={can("MANAGE_COMMUNITY")}
      />
    );
  }
  return <FixtureRulesEditor community={community} />;
}

function LiveRulesEditor({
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
        Sign in to edit rules.
      </div>
    );
  }
  if (headerQ.isLoading) {
    return (
      <div className="flex min-h-[30vh] items-center justify-center text-sm text-glitch-muted">
        Loading rules…
      </div>
    );
  }
  if (headerQ.isError || !headerQ.data) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        {headerQ.error instanceof Error
          ? headerQ.error.message
          : "Failed to load."}
      </div>
    );
  }

  const meta = communityHeaderToAdminMeta(headerQ.data);

  return (
    <LiveRulesEditorForm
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

function LiveRulesEditorForm({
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
  const [rules, setRules] = useState<string[]>(() => [...meta.rules]);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const readOnly =
    !canManage || meta.lifecycleState !== "ACTIVE" || busy;

  function move(i: number, dir: -1 | 1) {
    const j = i + dir;
    if (j < 0 || j >= rules.length) return;
    setRules((prev) => {
      const next = [...prev];
      const tmp = next[i]!;
      next[i] = next[j]!;
      next[j] = tmp;
      return next;
    });
  }

  async function onSave() {
    setBusy(true);
    setNotice(null);
    try {
      const draft = { ...draftFromMeta(meta), rules };
      const updated = await getCommunityClient().patchCommunity(
        accessToken,
        community.id,
        patchCommunityBodyFromDraft(draft),
      );
      const next = communityHeaderToAdminMeta(updated);
      setRules([...next.rules]);
      setNotice("Rules saved.");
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
    <RulesEditorLayout
      subtitle="Live #4 — persisted in Community settings.rules"
      rules={rules}
      setRules={setRules}
      move={move}
      readOnly={readOnly}
      allowed={canManage}
      notice={notice}
      onSave={() => void onSave()}
      showSave={canManage}
    />
  );
}

function FixtureRulesEditor({ community }: { community: CommunityWorld }) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensure = useCommunityAdminStore((s) => s.ensureBundle);
  const saveSettings = useCommunityAdminStore((s) => s.saveSettings);
  const meta = useCommunityAdminStore(
    (s) => s.bundles[community.id]?.meta ?? ensure(community.id).meta,
  );
  const peopleEnsure = useCommunityPeopleStore((s) => s.ensureBundle);
  const members = useCommunityPeopleStore(
    (s) =>
      s.bundles[community.id]?.members ?? peopleEnsure(community.id).members,
  );

  const [rules, setRules] = useState<string[]>(() => [...meta.rules]);

  const allowed = canManageCommunity(persona) || persona === "owner";
  const readOnly = !allowed || meta.lifecycleState !== "ACTIVE";

  function move(i: number, dir: -1 | 1) {
    const j = i + dir;
    if (j < 0 || j >= rules.length) return;
    setRules((prev) => {
      const next = [...prev];
      const tmp = next[i]!;
      next[i] = next[j]!;
      next[j] = tmp;
      return next;
    });
  }

  function onSave() {
    const draft = { ...draftFromMeta(meta), rules };
    const label = actorLabelForPersona(persona, members, meta.ownerUserId);
    saveSettings(community.id, draft, label);
  }

  return (
    <RulesEditorLayout
      subtitle="Community guidelines shown on preview surfaces."
      rules={rules}
      setRules={setRules}
      move={move}
      readOnly={readOnly}
      allowed={allowed}
      notice={null}
      onSave={onSave}
      showSave={allowed}
    />
  );
}

function RulesEditorLayout({
  subtitle,
  rules,
  setRules,
  move,
  readOnly,
  allowed,
  notice,
  onSave,
  showSave,
}: {
  subtitle: string;
  rules: string[];
  setRules: Dispatch<SetStateAction<string[]>>;
  move: (i: number, dir: -1 | 1) => void;
  readOnly: boolean;
  allowed: boolean;
  notice: string | null;
  onSave: () => void;
  showSave: boolean;
}) {
  return (
    <div className="mx-auto max-w-xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          Rules
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">{subtitle}</p>
      </div>

      {!allowed ? (
        <p className="text-sm text-glitch-muted">Requires MANAGE_COMMUNITY.</p>
      ) : null}

      <ul className="space-y-2">
        {rules.map((rule, i) => (
          <li
            key={i}
            className="flex items-start gap-2 rounded-lg border border-glitch-border/70 px-2 py-2"
          >
            <div className="flex flex-col gap-0.5 pt-1">
              <button
                type="button"
                disabled={readOnly || i === 0}
                aria-label="Move up"
                className="text-glitch-muted disabled:opacity-30"
                onClick={() => move(i, -1)}
              >
                <GripVertical className="size-4" />
              </button>
            </div>
            <Input
              value={rule}
              disabled={readOnly}
              onChange={(e) =>
                setRules((prev) =>
                  prev.map((r, idx) => (idx === i ? e.target.value : r)),
                )
              }
              className="border-glitch-border bg-glitch-bg"
            />
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              disabled={readOnly}
              aria-label="Remove rule"
              onClick={() =>
                setRules((prev) => prev.filter((_, idx) => idx !== i))
              }
            >
              <Trash2 className="size-4" />
            </Button>
          </li>
        ))}
      </ul>

      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={readOnly}
          onClick={() => setRules((prev) => [...prev, "New rule"])}
        >
          <Plus className="size-4" />
          Add rule
        </Button>
        {showSave ? (
          <Button type="button" size="sm" disabled={readOnly} onClick={onSave}>
            Save rules
          </Button>
        ) : null}
      </div>
      {notice ? (
        <p className="text-xs text-glitch-muted" role="status">
          {notice}
        </p>
      ) : null}

      <div className="rounded-xl border border-glitch-border/60 bg-glitch-surface/30 p-4">
        <p className="text-xs font-medium tracking-wide text-glitch-muted uppercase">
          Preview
        </p>
        <ol className="mt-2 list-decimal space-y-1 pl-5 text-sm text-glitch-text">
          {rules.filter(Boolean).map((r, i) => (
            <li key={i}>{r}</li>
          ))}
        </ol>
      </div>
    </div>
  );
}
