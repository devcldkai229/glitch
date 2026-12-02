"use client";

import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Sparkles } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import type { CommunityWorld } from "@/data/community/types";
import type { CommunityHeaderDto } from "@/lib/api/community-types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { workspaceHydrateQueryKey } from "@/hooks/use-workspace-hydrate";
import { getCommunityClient } from "@/lib/community/community-client";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { useT } from "@/i18n/provider";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

/**
 * Community AI consent (GL-ADR-029): off by default. When on, Search builds
 * conversation embeddings and members can ask questions with cited answers;
 * opted-out channels are never embedded or used as evidence. Keyword search
 * works either way. Community re-checks MANAGE_COMMUNITY on save.
 */
export function CommunityAiSettings({ community }: { community: CommunityWorld }) {
  const t = useT();
  const { accessToken, can } = useLiveCommunityGate();
  const canManage = can("MANAGE_COMMUNITY");
  const headerQ = useQuery({
    queryKey: [...communityQueryKeys.workspace(community.id), "header"],
    queryFn: () => {
      if (!accessToken) throw new Error(t("common.sessionExpired"));
      return getCommunityClient().getHeader(accessToken, community.id);
    },
    enabled: Boolean(accessToken),
  });

  if (!accessToken || headerQ.isLoading) {
    return <div className="flex min-h-[30vh] items-center justify-center text-sm text-glitch-muted">{t("aiSettings.loading")}</div>;
  }
  if (headerQ.isError || !headerQ.data) {
    return (
      <div className="mx-auto flex max-w-xl flex-col items-start gap-2 px-4 py-6 text-sm text-glitch-muted">
        {t("aiSettings.loadFailed")}
        <Button size="sm" variant="outline" onClick={() => void headerQ.refetch()}>{t("common.retry")}</Button>
      </div>
    );
  }
  const h = headerQ.data;
  return (
    <AiSettingsForm
      key={`${h.id}:${h.version}`}
      community={community}
      header={h}
      accessToken={accessToken}
      canManage={canManage}
      onSaved={() => void headerQ.refetch()}
    />
  );
}

function AiSettingsForm({
  community,
  header,
  accessToken,
  canManage,
  onSaved,
}: {
  community: CommunityWorld;
  header: CommunityHeaderDto;
  accessToken: string;
  canManage: boolean;
  onSaved: () => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const channels = useCommunityWorkspaceStore((s) => s.bundles[community.id]?.channels ?? []);
  const [enabled, setEnabled] = useState(Boolean(header.ai?.enabled));
  const [disabled, setDisabled] = useState<Set<string>>(() => new Set(header.ai?.disabled_channel_ids ?? []));
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const readOnly = !canManage || header.state !== "ACTIVE" || busy;
  const textChannels = channels.filter((c) => c.state !== "DELETED" && c.channelType !== "LIVE");

  function toggleChannel(id: string, on: boolean) {
    setDisabled((prev) => {
      const next = new Set(prev);
      if (on) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  async function save() {
    setBusy(true);
    setNotice(null);
    try {
      await getCommunityClient().patchCommunity(accessToken, community.id, {
        version: header.version,
        ai: { enabled, disabled_channel_ids: [...disabled] },
      });
      setNotice(t("aiSettings.saved"));
      void queryClient.invalidateQueries({ queryKey: workspaceHydrateQueryKey(community.slug) });
      void queryClient.invalidateQueries({ queryKey: communityQueryKeys.workspace(community.id) });
      onSaved();
    } catch {
      setNotice(t("aiSettings.saveFailed"));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto max-w-xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="flex items-center gap-2 font-display text-2xl font-semibold text-glitch-text">
          <Sparkles className="size-5 text-glitch-accent" aria-hidden />
          {t("aiSettings.title")}
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">{t("aiSettings.subtitle")}</p>
      </div>
      {!canManage ? <p className="text-sm text-glitch-muted">{t("aiSettings.noAccess")}</p> : null}

      <section className="flex items-start justify-between gap-4 rounded-xl border border-glitch-border/70 p-4">
        <div>
          <label htmlFor="ai-enabled" className="font-medium text-glitch-text">{t("aiSettings.enableLabel")}</label>
          <p className="mt-1 text-xs text-glitch-muted">{t("aiSettings.enableHint")}</p>
        </div>
        <Switch id="ai-enabled" checked={enabled} disabled={readOnly} onCheckedChange={(v) => setEnabled(Boolean(v))} />
      </section>

      <section className="rounded-xl border border-glitch-border/60 bg-glitch-surface/30 p-4 text-xs leading-relaxed text-glitch-muted">
        <p className="font-medium text-glitch-text">{t("aiSettings.dataTitle")}</p>
        <ul className="mt-2 list-disc space-y-1 pl-4">
          <li>{t("aiSettings.data1")}</li>
          <li>{t("aiSettings.data2")}</li>
          <li>{t("aiSettings.data3")}</li>
          <li>{t("aiSettings.data4")}</li>
        </ul>
      </section>

      {enabled ? (
        <section>
          <h2 className="text-sm font-medium text-glitch-text">{t("aiSettings.channelsTitle")}</h2>
          <p className="mt-1 text-xs text-glitch-muted">{t("aiSettings.channelsHint")}</p>
          <ul className="mt-3 divide-y divide-glitch-border/50 rounded-xl border border-glitch-border/70">
            {textChannels.map((c) => {
              const on = !disabled.has(c.id);
              return (
                <li key={c.id} className="flex items-center justify-between gap-3 px-4 py-2.5">
                  <label htmlFor={`ai-ch-${c.id}`} className="truncate text-sm text-glitch-text">#{c.name}</label>
                  <Switch id={`ai-ch-${c.id}`} checked={on} disabled={readOnly}
                    onCheckedChange={(v) => toggleChannel(c.id, Boolean(v))} />
                </li>
              );
            })}
          </ul>
        </section>
      ) : null}

      {canManage ? (
        <div className="flex items-center gap-3">
          <Button type="button" size="sm" disabled={readOnly} onClick={() => void save()}>{t("aiSettings.save")}</Button>
          {notice ? <p className="text-xs text-glitch-muted" role="status">{notice}</p> : null}
        </div>
      ) : null}
    </div>
  );
}
