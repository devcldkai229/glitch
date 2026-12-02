"use client";

import { useState, type Dispatch, type SetStateAction } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { GripVertical, Plus, ScrollText, Sparkles, Trash2 } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { workspaceHydrateQueryKey } from "@/hooks/use-workspace-hydrate";
import { draftFromMeta } from "@/lib/community/admin-settings";
import { getCommunityClient } from "@/lib/community/community-client";
import { communityHeaderToAdminMeta, patchCommunityBodyFromDraft } from "@/lib/community/mappers";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { useT } from "@/i18n/provider";

export function CommunityRulesEditor({
  community,
}: {
  community: CommunityWorld;
}) {
  const { accessToken, can } = useLiveCommunityGate();
  return (
    <LiveRulesEditor
      community={community}
      accessToken={accessToken}
      canManage={can("MANAGE_COMMUNITY")}
    />
  );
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
        {t("rulesEditor.signIn")}
      </div>
    );
  }
  if (headerQ.isLoading) {
    return (
      <div className="flex min-h-[30vh] items-center justify-center text-sm text-glitch-muted">
        {t("rulesEditor.loading")}
      </div>
    );
  }
  if (headerQ.isError || !headerQ.data) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        {headerQ.error instanceof Error
          ? headerQ.error.message
          : t("rulesEditor.loadFailed")}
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
  const t = useT();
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
      setNotice(t("rulesEditor.saved"));
      void queryClient.invalidateQueries({
        queryKey: workspaceHydrateQueryKey(community.slug),
      });
      void queryClient.invalidateQueries({
        queryKey: communityQueryKeys.workspace(community.id),
      });
      onHeaderRefresh();
    } catch {
      setNotice(t("rulesEditor.saveFailed"));
    } finally {
      setBusy(false);
    }
  }

  return (
    <RulesEditorLayout
      subtitle={t("rulesEditor.subtitle")}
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
  const t = useT();
  return (
    <div className="mx-auto max-w-xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          {t("rulesEditor.title")}
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">{subtitle}</p>
      </div>

      {!allowed ? (
        <p className="text-sm text-glitch-muted">{t("rulesEditor.noAccess")}</p>
      ) : null}

      {rules.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-glitch-border bg-glitch-surface/30 px-6 py-8 text-center" data-testid="rules-empty">
          <span className="mx-auto grid size-11 place-items-center rounded-full bg-glitch-accent/15 text-glitch-accent ring-1 ring-glitch-accent/30">
            <ScrollText className="size-5" aria-hidden />
          </span>
          <p className="mt-3 font-display font-semibold text-glitch-text">{t("rulesEditor.emptyTitle")}</p>
          <p className="mx-auto mt-1 max-w-sm text-sm text-glitch-muted">{t("rulesEditor.emptyBody")}</p>
          {!readOnly ? (
            <Button
              type="button"
              size="sm"
              className="mt-4"
              data-testid="rules-suggested"
              onClick={() => setRules([t("rulesEditor.suggested.respect"), t("rulesEditor.suggested.noSpam"), t("rulesEditor.suggested.onTopic")])}
            >
              <Sparkles className="size-4" />
              {t("rulesEditor.useSuggested")}
            </Button>
          ) : null}
        </div>
      ) : null}

      <ul className="space-y-2">
        {rules.map((rule, i) => (
          <li
            key={i}
            className="flex items-center gap-2 rounded-lg border border-glitch-border/70 px-2 py-2"
          >
            <span className="grid size-6 shrink-0 place-items-center rounded-full bg-glitch-surface-2 text-xs font-semibold text-glitch-muted tabular-nums">
              {i + 1}
            </span>
            <div className="flex flex-col gap-0.5">
              <button
                type="button"
                disabled={readOnly || i === 0}
                aria-label={t("rulesEditor.moveUp")}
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
              aria-label={t("rulesEditor.remove")}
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
          onClick={() => setRules((prev) => [...prev, t("rulesEditor.newRule")])}
        >
          <Plus className="size-4" />
          {t("rulesEditor.add")}
        </Button>
        {showSave ? (
          <Button type="button" size="sm" disabled={readOnly} onClick={onSave}>
            {t("rulesEditor.save")}
          </Button>
        ) : null}
      </div>
      {notice ? (
        <p className="text-xs text-glitch-muted" role="status">
          {notice}
        </p>
      ) : null}

      {rules.some(Boolean) ? (
        <div className="rounded-xl border border-glitch-border/60 bg-glitch-surface/30 p-4">
          <p className="text-xs font-medium tracking-wide text-glitch-muted uppercase">
            {t("rulesEditor.preview")}
          </p>
          <ol className="mt-2 list-decimal space-y-1 pl-5 text-sm text-glitch-text">
            {rules.filter(Boolean).map((r, i) => (
              <li key={i}>{r}</li>
            ))}
          </ol>
        </div>
      ) : null}
    </div>
  );
}
