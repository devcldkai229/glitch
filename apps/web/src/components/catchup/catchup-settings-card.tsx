"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2 } from "lucide-react";
import { useMemo, useState } from "react";
import { toast } from "sonner";

import { ErrorState } from "@/components/common/states";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { getCatchupSettings, putCatchupSettings, type CatchupSettingsWire } from "@/lib/catchup/api";
import { browserTimezone, deliverySlots } from "@/lib/catchup/schedule";

const KEY = ["catchup", "settings"] as const;
const SELECT = "w-full rounded-lg border border-glitch-border bg-glitch-bg px-3 py-2 text-sm text-glitch-text disabled:opacity-60";

function timezones(current: string): string[] {
  let all: string[] = [];
  try {
    all = (Intl as unknown as { supportedValuesOf?: (k: string) => string[] }).supportedValuesOf?.("timeZone") ?? [];
  } catch {
    all = [];
  }
  if (all.length === 0) all = ["Asia/Ho_Chi_Minh", "Asia/Bangkok", "Asia/Singapore", "Asia/Tokyo", "Europe/London", "America/New_York", "UTC"];
  return all.includes(current) ? all : [current, ...all];
}

/** Daily digest settings (AI-5): on/off, delivery time, timezone, language. Saved with If-Match. */
export function CatchupSettingsCard() {
  const t = useT();
  const queryClient = useQueryClient();
  const q = useQuery({ queryKey: KEY, queryFn: getCatchupSettings, staleTime: 60_000 });
  const [edit, setDraft] = useState<Omit<CatchupSettingsWire, "version"> | null>(null);
  const saved = useMemo(() => {
    if (!q.data) return null;
    const { version, ...rest } = q.data;
    // A user who never saved gets their browser's zone proposed.
    return version === 0 ? { ...rest, timezone: browserTimezone() } : rest;
  }, [q.data]);
  const draft = edit ?? saved;

  const zones = useMemo(() => timezones(draft?.timezone ?? "Asia/Ho_Chi_Minh"), [draft?.timezone]);
  const slots = useMemo(() => deliverySlots(), []);

  const save = useMutation({
    mutationFn: (body: Omit<CatchupSettingsWire, "version">) => putCatchupSettings(body, q.data?.version ?? 0),
    onSuccess: (next) => {
      queryClient.setQueryData(KEY, next);
      setDraft(null);
      toast.success(t("catchup.settings.saved"));
    },
    onError: (e) => {
      if (e instanceof BffError && (e.status === 409 || e.status === 412)) {
        toast.error(t("catchup.settings.conflict"));
        setDraft(null);
        void q.refetch();
      } else {
        toast.error(t("catchup.settings.failed"));
      }
    },
  });

  if (q.isError) {
    return <ErrorState compact title={t("catchup.settings.loadFailed")} onRetry={() => void q.refetch()} />;
  }
  if (!draft) return <div className="h-40 animate-pulse rounded-2xl bg-glitch-surface motion-reduce:animate-none" />;

  const dirty =
    !q.data ||
    q.data.daily_enabled !== draft.daily_enabled ||
    q.data.delivery_local_time !== draft.delivery_local_time ||
    q.data.timezone !== draft.timezone ||
    q.data.language !== draft.language ||
    q.data.version === 0;

  return (
    <section aria-labelledby="catchup-settings" className="space-y-4 rounded-2xl bg-glitch-surface p-4 ring-1 ring-glitch-border/60 sm:p-5">
      <div className="flex items-start justify-between gap-4">
        <div>
          <h2 id="catchup-settings" className="text-sm font-semibold text-glitch-text">
            {t("catchup.settings.title")}
          </h2>
          <p className="mt-0.5 text-xs text-glitch-muted">{t("catchup.settings.body")}</p>
        </div>
        <Switch
          id="catchup-daily"
          aria-label={t("catchup.settings.enable")}
          checked={draft.daily_enabled}
          onCheckedChange={(v) => setDraft({ ...draft, daily_enabled: Boolean(v) })}
        />
      </div>
      <div className="grid gap-3 sm:grid-cols-3">
        <label className="block space-y-1.5">
          <span className="text-xs font-medium text-glitch-muted">{t("catchup.settings.time")}</span>
          <select
            className={SELECT}
            value={draft.delivery_local_time}
            disabled={!draft.daily_enabled}
            onChange={(e) => setDraft({ ...draft, delivery_local_time: e.target.value })}
          >
            {slots.map((s) => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
          </select>
        </label>
        <label className="block space-y-1.5">
          <span className="text-xs font-medium text-glitch-muted">{t("catchup.settings.timezone")}</span>
          <select
            className={SELECT}
            value={draft.timezone}
            disabled={!draft.daily_enabled}
            onChange={(e) => setDraft({ ...draft, timezone: e.target.value })}
          >
            {zones.map((z) => (
              <option key={z} value={z}>
                {z}
              </option>
            ))}
          </select>
        </label>
        <label className="block space-y-1.5">
          <span className="text-xs font-medium text-glitch-muted">{t("catchup.settings.language")}</span>
          <select
            className={SELECT}
            value={draft.language}
            onChange={(e) => setDraft({ ...draft, language: e.target.value === "en" ? "en" : "vi" })}
          >
            <option value="vi">Tiếng Việt</option>
            <option value="en">English</option>
          </select>
        </label>
      </div>
      <div className="flex justify-end">
        <Button size="sm" disabled={!dirty || save.isPending} onClick={() => save.mutate(draft)}>
          {save.isPending ? <Loader2 className="size-4 animate-spin motion-reduce:animate-none" aria-hidden /> : null}
          {t("catchup.settings.save")}
        </Button>
      </div>
    </section>
  );
}
