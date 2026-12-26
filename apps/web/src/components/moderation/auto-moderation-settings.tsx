"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ShieldAlert } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { ErrorState } from "@/components/common/states";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import type { CommunityWorld } from "@/data/community/types";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import {
  getModerationSettings,
  putModerationSettings,
  tryModeration,
  type ModerationFindingWire,
  type ModerationMode,
  type ModerationSettingsWire,
} from "@/lib/moderation/api";
import { parseList, sameList } from "@/lib/moderation/lists";
import { cn } from "@/lib/utils";

const MODES: ModerationMode[] = ["OFF", "FLAG", "AUTO_HIDE"];
const settingsKey = (communityId: string) => ["moderation", "settings", communityId] as const;

/**
 * Automatic moderation of a community (AI-1, GL-ADR-070): off by default.
 * It only files reports for people to decide, and may hide a message until
 * they do; it never bans anyone. Moderation re-checks MANAGE_COMMUNITY.
 */
export function AutoModerationSettings({ community }: { community: CommunityWorld }) {
  const t = useT();
  const q = useQuery({ queryKey: settingsKey(community.id), queryFn: () => getModerationSettings(community.id), retry: false });
  return (
    <section className="rounded-2xl border border-glitch-border bg-glitch-surface/40 p-4 sm:p-5" data-testid="auto-moderation">
      <h2 className="flex items-center gap-2 font-display text-lg font-semibold text-glitch-text">
        <ShieldAlert className="size-4 text-glitch-accent" aria-hidden />
        {t("moderation.auto.title")}
      </h2>
      <p className="mt-1 max-w-xl text-sm text-glitch-muted">{t("moderation.auto.subtitle")}</p>
      {q.isPending ? (
        <Skeleton className="mt-4 h-40 w-full rounded-xl" />
      ) : q.isError || !q.data ? (
        <ErrorState compact title={t("moderation.auto.loadFailed")} onRetry={() => void q.refetch()} />
      ) : (
        <SettingsForm key={q.data.version} slug={community.slug} settings={q.data} />
      )}
    </section>
  );
}

function SettingsForm({ slug, settings }: { slug: string; settings: ModerationSettingsWire }) {
  const t = useT();
  const fmt = useFormat();
  const queryClient = useQueryClient();
  const [mode, setMode] = useState(settings.mode);
  const [categories, setCategories] = useState<string[]>(settings.categories);
  const [words, setWords] = useState(settings.blocked_words.join("\n"));
  const [domains, setDomains] = useState(settings.blocked_domains.join("\n"));
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const picked = settings.available_categories.filter((c) => categories.includes(c));
  const dirty =
    mode !== settings.mode ||
    !sameList(picked, settings.categories) ||
    !sameList(parseList(words), settings.blocked_words) ||
    !sameList(parseList(domains), settings.blocked_domains);

  async function save() {
    setBusy(true);
    setNotice(null);
    try {
      const next = await putModerationSettings(
        settings.community_id,
        { mode, categories: picked, blocked_words: parseList(words), blocked_domains: parseList(domains) },
        settings.version,
      );
      queryClient.setQueryData(settingsKey(settings.community_id), next);
    } catch (e) {
      const status = e instanceof BffError ? e.status : 0;
      setNotice(t(status === 412 ? "moderation.auto.conflict" : status === 400 ? "moderation.auto.invalid" : "moderation.auto.saveFailed"));
      if (status === 412) void queryClient.invalidateQueries({ queryKey: settingsKey(settings.community_id) });
    } finally {
      setBusy(false);
    }
  }

  const stats = settings.last_30_days;
  return (
    <div className="mt-4 space-y-5">
      <fieldset disabled={busy}>
        <legend className="text-sm font-medium text-glitch-text">{t("moderation.auto.modeTitle")}</legend>
        <div className="mt-2 grid gap-2 sm:grid-cols-3">
          {MODES.map((m) => (
            <label
              key={m}
              className={cn(
                "cursor-pointer rounded-xl border px-3 py-2.5 focus-within:ring-2 focus-within:ring-glitch-accent",
                mode === m ? "border-glitch-accent bg-glitch-accent/10" : "border-glitch-border/70 hover:bg-glitch-surface/60",
              )}
            >
              <input type="radio" name="moderation-mode" value={m} checked={mode === m} onChange={() => setMode(m)} className="sr-only" />
              <span className="block text-sm font-medium text-glitch-text">{t(`moderation.auto.mode.${m}`)}</span>
              <span className="mt-0.5 block text-xs text-glitch-muted">{t(`moderation.auto.modeHint.${m}`)}</span>
            </label>
          ))}
        </div>
      </fieldset>

      {mode !== "OFF" ? (
        <>
          {!settings.ai_enabled ? (
            <p className="rounded-xl border border-amber-400/30 bg-amber-400/5 px-3 py-2 text-xs text-amber-200">
              {t("moderation.auto.noAi")}{" "}
              <Link href={`/app/communities/${slug}/settings/ai`} className="underline underline-offset-2">
                {t("moderation.auto.aiLink")}
              </Link>
            </p>
          ) : null}
          <div>
            <h3 className="text-sm font-medium text-glitch-text">{t("moderation.auto.categoriesTitle")}</h3>
            <p className="mt-0.5 text-xs text-glitch-muted">{t("moderation.auto.categoriesHint")}</p>
            <ul className="mt-2 grid gap-2 sm:grid-cols-2">
              {settings.available_categories.map((c) => (
                <li key={c} className="flex items-center justify-between gap-3 rounded-xl border border-glitch-border/70 px-3 py-2">
                  <label htmlFor={`mod-cat-${c}`} className="text-sm text-glitch-text">{t(`moderation.category.${c}`)}</label>
                  <Switch
                    id={`mod-cat-${c}`}
                    checked={categories.includes(c)}
                    disabled={busy || !settings.ai_enabled}
                    onCheckedChange={(on) => setCategories((prev) => (on ? [...prev, c] : prev.filter((x) => x !== c)))}
                  />
                </li>
              ))}
            </ul>
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <ListField id="mod-words" label={t("moderation.auto.words")} hint={t("moderation.auto.wordsHint")} value={words} disabled={busy} onChange={setWords} />
            <ListField id="mod-domains" label={t("moderation.auto.domains")} hint={t("moderation.auto.domainsHint")} value={domains} disabled={busy} onChange={setDomains} />
          </div>
        </>
      ) : null}

      <div className="flex flex-wrap items-center gap-3">
        <Button type="button" size="sm" disabled={busy || !dirty} onClick={() => void save()} data-testid="auto-moderation-save">
          {t("moderation.auto.save")}
        </Button>
        <p className="text-xs text-glitch-muted" role="status" aria-live="polite">
          {notice ?? (dirty ? t("moderation.auto.unsaved") : null)}
        </p>
      </div>

      {settings.mode !== "OFF" ? (
        <>
          <TryText communityId={settings.community_id} />
          <div>
            <h3 className="text-sm font-medium text-glitch-text">{t("moderation.auto.statsTitle")}</h3>
            <dl className="mt-2 grid grid-cols-2 gap-2 sm:grid-cols-5">
              {(["flagged", "hidden", "upheld", "overturned", "waiting"] as const).map((k) => (
                <div key={k} className="rounded-xl border border-glitch-border/70 px-3 py-2">
                  <dt className="text-[11px] text-glitch-muted">{t(`moderation.auto.stats.${k}`)}</dt>
                  <dd className="font-display text-xl font-semibold tabular-nums text-glitch-text">{fmt.number(stats[k])}</dd>
                </div>
              ))}
            </dl>
          </div>
        </>
      ) : null}
      <p className="text-xs text-glitch-muted">{t("moderation.auto.privacy")}</p>
    </div>
  );
}

function ListField({ id, label, hint, value, disabled, onChange }: {
  id: string;
  label: string;
  hint: string;
  value: string;
  disabled: boolean;
  onChange: (v: string) => void;
}) {
  return (
    <div>
      <label htmlFor={id} className="text-sm font-medium text-glitch-text">{label}</label>
      <Textarea id={id} rows={4} value={value} disabled={disabled} aria-describedby={`${id}-hint`} className="mt-1.5" onChange={(e) => onChange(e.target.value)} />
      <p id={`${id}-hint`} className="mt-1 text-xs text-glitch-muted">{hint}</p>
    </div>
  );
}

function TryText({ communityId }: { communityId: string }) {
  const t = useT();
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<ModerationFindingWire | "clean" | "failed" | null>(null);

  async function run() {
    setBusy(true);
    setResult(null);
    try {
      setResult((await tryModeration(communityId, text.trim())).finding ?? "clean");
    } catch {
      setResult("failed");
    } finally {
      setBusy(false);
    }
  }

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        void run();
      }}
    >
      <label htmlFor="mod-try" className="text-sm font-medium text-glitch-text">{t("moderation.auto.tryTitle")}</label>
      <div className="mt-1.5 flex gap-2">
        <Input id="mod-try" value={text} maxLength={2000} placeholder={t("moderation.auto.tryPlaceholder")} onChange={(e) => setText(e.target.value)} />
        <Button type="submit" size="sm" variant="outline" className="h-9 shrink-0" disabled={busy || !text.trim()}>
          {busy ? t("moderation.auto.trying") : t("moderation.auto.tryButton")}
        </Button>
      </div>
      <p className="mt-1.5 min-h-4 text-xs text-glitch-muted" role="status" aria-live="polite" data-testid="mod-try-result">
        {result === "clean"
          ? t("moderation.auto.tryClean")
          : result === "failed"
            ? t("moderation.auto.tryFailed")
            : result
              ? t(result.action === "HIDE" ? "moderation.auto.tryHide" : "moderation.auto.tryFlag", {
                  category: t(`moderation.category.${result.category}`),
                  score: Math.round(result.score * 100),
                })
              : null}
      </p>
    </form>
  );
}
