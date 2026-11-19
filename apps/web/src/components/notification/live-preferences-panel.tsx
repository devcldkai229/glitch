"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AtSign, Bell, BellOff, BellRing, Globe2, Mail, Users } from "lucide-react";
import { useMemo, useState } from "react";
import { toast } from "sonner";

import { PageHeader, SettingsRow, SettingsSection } from "@/components/common/layout";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/common/states";
import { CommunityIcon } from "@/components/common/user-avatar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { useShell } from "@/hooks/bff/use-shell";
import { bffFetch, BffError } from "@/lib/bff/client";
import { bffKeys } from "@/lib/bff/query-keys";
import { cn } from "@/lib/utils";

type Scope = "GLOBAL" | "COMMUNITY" | "CHANNEL";

type PrefWire = {
  scope: Scope;
  community_id: string | null;
  channel_id: string | null;
  mute_until: string | null;
  mentions_only: boolean;
  deliver_in_app: boolean;
  deliver_email: boolean;
  digest_mode: string;
  version: number;
};

type PrefsResponse = { items: PrefWire[]; defaults: { deliver_in_app: boolean; mentions_only: boolean } };

type Draft = Pick<PrefWire, "mute_until" | "mentions_only" | "deliver_in_app">;

const MUTES: { label: string; hours: number | null }[] = [
  { label: "1 hour", hours: 1 },
  { label: "8 hours", hours: 8 },
  { label: "24 hours", hours: 24 },
  { label: "1 week", hours: 24 * 7 },
];

function muted(p: { mute_until: string | null } | undefined): boolean {
  return Boolean(p?.mute_until && new Date(p.mute_until).getTime() > Date.now());
}

function usePrefs() {
  return useQuery({
    queryKey: bffKeys.notificationPrefs(),
    queryFn: ({ signal }) => bffFetch<PrefsResponse>("/api/gw/notification/v1/notification-preferences", { signal }),
    staleTime: 5 * 60_000,
  });
}

function useSavePref() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (v: { scope: Scope; communityId?: string; current?: PrefWire; draft: Draft }) =>
      bffFetch<PrefWire>(`/api/gw/notification/v1/notification-preferences/${v.scope}`, {
        method: "PUT",
        headers: v.current ? { "If-Match": `"${v.current.version}"` } : undefined,
        body: { community_id: v.communityId, ...v.draft },
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["notification", "prefs"] });
    },
    onError: (err) => {
      void qc.invalidateQueries({ queryKey: ["notification", "prefs"] });
      toast.error(err instanceof BffError && err.status === 412 ? "Changed on another device — reloaded, try again." : "Couldn't save that setting.");
    },
  });
}

function useResetPref() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (communityId: string) =>
      bffFetch(`/api/gw/notification/v1/notification-preferences/COMMUNITY?community_id=${communityId}`, { method: "DELETE" }),
    onSettled: () => void qc.invalidateQueries({ queryKey: ["notification", "prefs"] }),
  });
}

function MuteControl({ value, onMute, onUnmute, disabled }: { value: boolean; onMute: (h: number) => void; onUnmute: () => void; disabled?: boolean }) {
  if (value) {
    return (
      <Button size="sm" variant="outline" onClick={onUnmute} disabled={disabled}>
        <BellRing /> Unmute
      </Button>
    );
  }
  return (
    <div className="flex flex-wrap justify-end gap-1">
      {MUTES.map((m) => (
        <Button key={m.label} size="xs" variant="ghost" onClick={() => onMute(m.hours ?? 24)} disabled={disabled}>
          {m.label}
        </Button>
      ))}
    </div>
  );
}

/** Notification preferences (#8–#10): global defaults plus per-community overrides. */
export function LivePreferencesPanel() {
  const prefs = usePrefs();
  const shell = useShell();
  const save = useSavePref();
  const reset = useResetPref();
  const [selected, setSelected] = useState<string | null>(null);

  const global = prefs.data?.items.find((p) => p.scope === "GLOBAL");
  const g: Draft = {
    mute_until: global?.mute_until ?? null,
    mentions_only: global?.mentions_only ?? prefs.data?.defaults.mentions_only ?? false,
    deliver_in_app: global?.deliver_in_app ?? prefs.data?.defaults.deliver_in_app ?? true,
  };
  const overrides = useMemo(() => {
    const m = new Map<string, PrefWire>();
    for (const p of prefs.data?.items ?? []) if (p.scope === "COMMUNITY" && p.community_id) m.set(p.community_id, p);
    return m;
  }, [prefs.data]);
  const communities = shell.data?.communities ?? [];
  const current = selected ?? communities[0]?.id ?? null;
  const override = current ? overrides.get(current) : undefined;
  const effective: Draft = override ? { mute_until: override.mute_until, mentions_only: override.mentions_only, deliver_in_app: override.deliver_in_app } : g;

  const saveGlobal = (patch: Partial<Draft>) => save.mutate({ scope: "GLOBAL", current: global, draft: { ...g, ...patch } });
  const saveCommunity = (patch: Partial<Draft>) =>
    current && save.mutate({ scope: "COMMUNITY", communityId: current, current: override, draft: { ...effective, ...patch } });
  const hoursFromNow = (h: number) => new Date(Date.now() + h * 3_600_000).toISOString();

  return (
    <div className="space-y-6">
      <PageHeader icon={Bell} title="Notification settings" subtitle="Choose what reaches you, and where." />

      {prefs.isPending ? (
        <div className="rounded-2xl border border-glitch-border/70 bg-glitch-surface p-5">
          <ListSkeleton rows={3} avatar={false} />
        </div>
      ) : prefs.isError ? (
        <ErrorState onRetry={() => void prefs.refetch()} />
      ) : (
        <>
          <SettingsSection icon={Globe2} title="Everywhere" description="Your default for every community and channel.">
            <SettingsRow
              label="In-app notifications"
              hint="Mentions and replies in your inbox and on the bell."
              control={<Switch checked={g.deliver_in_app} onCheckedChange={(v) => saveGlobal({ deliver_in_app: v })} aria-label="In-app notifications" />}
            />
            <SettingsRow
              label="Only when I'm mentioned"
              hint="Skip replies to your messages unless you are @mentioned."
              control={<Switch checked={g.mentions_only} onCheckedChange={(v) => saveGlobal({ mentions_only: v })} aria-label="Only mentions" />}
            />
            <SettingsRow
              label={muted(global) ? `Paused until ${new Date(global!.mute_until!).toLocaleString()}` : "Pause notifications"}
              hint="Nothing new arrives while paused. System notices still do."
              control={
                <MuteControl
                  value={muted(global)}
                  disabled={save.isPending}
                  onMute={(h) => saveGlobal({ mute_until: hoursFromNow(h) })}
                  onUnmute={() => saveGlobal({ mute_until: null })}
                />
              }
            />
            <SettingsRow
              label="Email"
              hint="Email and push delivery are not available yet."
              control={
                <span className="inline-flex items-center gap-2">
                  <Badge variant="secondary">
                    <Mail /> Soon
                  </Badge>
                  <Switch checked={false} disabled aria-label="Email notifications (not available yet)" />
                </span>
              }
            />
          </SettingsSection>

          <SettingsSection icon={Users} title="Per community" description="Overrides win over your default.">
            {communities.length === 0 ? (
              <EmptyState compact icon={Users} title="No communities yet" description="Join a community to tune its notifications." />
            ) : (
              <div className="grid gap-0 md:grid-cols-[14rem_1fr]">
                <ul className="max-h-80 space-y-0.5 overflow-y-auto border-glitch-border/60 p-2 md:border-r" aria-label="Communities">
                  {communities.map((c) => {
                    const o = overrides.get(c.id);
                    return (
                      <li key={c.id}>
                        <button
                          type="button"
                          onClick={() => setSelected(c.id)}
                          aria-current={current === c.id}
                          className={cn(
                            "flex w-full items-center gap-2.5 rounded-xl px-2 py-1.5 text-left text-sm transition-colors",
                            current === c.id ? "bg-glitch-accent/10 text-glitch-text" : "text-glitch-muted hover:bg-glitch-surface-2 hover:text-glitch-text",
                          )}
                        >
                          <CommunityIcon name={c.name} size="sm" className="size-8" />
                          <span className="min-w-0 flex-1 truncate">{c.name}</span>
                          {muted(o) ? <BellOff className="size-3.5 text-glitch-muted" aria-label="Muted" /> : o ? <span className="size-1.5 rounded-full bg-glitch-accent" aria-label="Custom" /> : null}
                        </button>
                      </li>
                    );
                  })}
                </ul>
                {current ? (
                  <div className="divide-y divide-glitch-border/50">
                    <div className="flex items-center justify-between gap-3 px-5 py-3">
                      <p className="text-sm text-glitch-muted">
                        {override ? "Custom settings for this community." : "Using your default settings."}
                      </p>
                      {override ? (
                        <Button size="sm" variant="ghost" disabled={reset.isPending} onClick={() => reset.mutate(current)}>
                          Use default
                        </Button>
                      ) : null}
                    </div>
                    <SettingsRow
                      label="In-app notifications"
                      control={<Switch checked={effective.deliver_in_app} onCheckedChange={(v) => saveCommunity({ deliver_in_app: v })} aria-label="In-app for this community" />}
                    />
                    <SettingsRow
                      label="Only when I'm mentioned"
                      hint="Replies are skipped unless you're @mentioned."
                      control={<Switch checked={effective.mentions_only} onCheckedChange={(v) => saveCommunity({ mentions_only: v })} aria-label="Only mentions in this community" />}
                    />
                    <SettingsRow
                      label={muted(effective) ? `Muted until ${new Date(effective.mute_until!).toLocaleString()}` : "Mute this community"}
                      control={
                        <MuteControl
                          value={muted(effective)}
                          disabled={save.isPending}
                          onMute={(h) => saveCommunity({ mute_until: hoursFromNow(h) })}
                          onUnmute={() => saveCommunity({ mute_until: null })}
                        />
                      }
                    />
                    <div className="flex items-center gap-2 px-5 py-3 text-xs text-glitch-muted">
                      <AtSign className="size-3.5" aria-hidden /> @everyone never sends a notification; large roles only highlight messages.
                    </div>
                  </div>
                ) : null}
              </div>
            )}
          </SettingsSection>
        </>
      )}
    </div>
  );
}
