"use client";

import { IconBrandGithub } from "@tabler/icons-react";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FileText, Globe, Loader2, Plus, RefreshCw, Trash2 } from "lucide-react";
import { useMemo, useState } from "react";
import { toast } from "sonner";

import { ErrorState } from "@/components/common/states";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import {
  addLensUrl,
  getLensSettings,
  type LensSettings,
  type LensSource,
  listLensSources,
  putLensSettings,
  removeLensBinding,
  startGithubConnect,
  syncLensBinding,
} from "@/lib/lens/api";
import { isGithubUrl, RETURN_KEY } from "@/lib/lens/flow";
import { cn } from "@/lib/utils";

import { LensActivity } from "./lens-activity";
import { LensAsk } from "./lens-ask";
import { LensConfirm } from "./lens-confirm";
import { lensErrorKey, sourceErrorKey } from "./lens-errors";

const BUSY_STATES = new Set(["PENDING", "SYNCING", "REMOVING"]);
const CHECKBOX = "mt-0.5 size-4 shrink-0 accent-[var(--glitch-accent)]";

function errKey(e: unknown): string {
  return e instanceof BffError ? lensErrorKey(e.code, e.status) : "lens.actionFailed";
}

/** Channel Lens panel (AI-9 D2): consent and settings, sources, connectors and Quick Ask. */
export function LensPanel({ channelId }: { channelId: string }) {
  const t = useT();
  const can = useMessagingCan();
  // UI affordance only: Lens re-checks MANAGE_CHANNELS on every call.
  const canManage = can("MANAGE_CHANNELS") || can("ADMINISTRATOR");
  const queryClient = useQueryClient();
  const settingsKey = ["lens", channelId, "settings"] as const;
  const [confirmOff, setConfirmOff] = useState(false);

  const settings = useQuery({
    queryKey: settingsKey,
    queryFn: ({ signal }) => getLensSettings(channelId, signal),
    staleTime: 30_000,
  });

  const save = useMutation({
    mutationFn: (body: { lens_enabled: boolean; cloud_for_private: boolean; consent_version: string }) =>
      putLensSettings(channelId, body, settings.data?.version ?? 0),
    onSuccess: (next, body) => {
      queryClient.setQueryData(settingsKey, next);
      void queryClient.invalidateQueries({ queryKey: ["lens", channelId, "sources"] });
      void queryClient.invalidateQueries({ queryKey: ["lens", channelId, "audit"] });
      if (body.lens_enabled !== settings.data?.lens_enabled) {
        toast.success(t(body.lens_enabled ? "lens.enabled" : "lens.disabled"));
      }
    },
    onError: (e) => {
      if (e instanceof BffError && (e.status === 409 || e.status === 412)) {
        toast.error(t("lens.conflict"));
        void settings.refetch();
      } else if (e instanceof BffError && e.code !== "http_error") {
        toast.error(t(errKey(e)));
      } else {
        toast.error(t("lens.saveFailed"));
      }
    },
  });

  if (settings.isError) {
    return <ErrorState compact title={t("lens.loadFailed")} onRetry={() => void settings.refetch()} />;
  }
  const s = settings.data;
  if (!s) return <div className="h-40 animate-pulse rounded-xl bg-glitch-surface motion-reduce:animate-none" />;

  if (!s.ai_enabled) {
    return <p className="rounded-lg bg-glitch-surface/60 px-3 py-3 text-xs text-glitch-text">{t("lens.aiOff")}</p>;
  }

  if (!s.lens_enabled) {
    return canManage ? (
      <div className="space-y-3">
        <EnableCard settings={s} pending={save.isPending} onEnable={() => save.mutate({ lens_enabled: true, cloud_for_private: false, consent_version: s.consent_version })} />
        {/* Who turned it off and what was purged stays visible while Lens is off. */}
        <LensActivity channelId={channelId} />
      </div>
    ) : (
      <p className="rounded-lg bg-glitch-surface/60 px-3 py-3 text-xs text-glitch-text">{t("lens.offMember")}</p>
    );
  }

  const consentOutdated = s.accepted_consent_version !== null && s.accepted_consent_version !== s.consent_version;

  return (
    <div className="space-y-5">
      {consentOutdated && canManage ? (
        <div className="space-y-2 rounded-lg border border-glitch-accent/40 bg-glitch-accent/5 px-3 py-2">
          <p className="text-xs text-glitch-text">{t("lens.consentUpdated")}</p>
          <Button
            size="sm"
            disabled={save.isPending}
            onClick={() => save.mutate({ lens_enabled: true, cloud_for_private: s.cloud_for_private, consent_version: s.consent_version })}
          >
            {t("lens.accept")}
          </Button>
        </div>
      ) : null}

      <LensAsk channelId={channelId} />

      <Sources channelId={channelId} canManage={canManage} />

      {canManage ? (
        <section aria-labelledby="lens-manage" className="space-y-4 border-t border-glitch-border/60 pt-4">
          <h3 id="lens-manage" className="text-[11px] font-semibold tracking-[0.06em] text-glitch-muted uppercase">
            {t("lens.manage")}
          </h3>
          <GithubConnect channelId={channelId} />
          <AddUrl channelId={channelId} />
          <div className="flex items-start justify-between gap-3">
            <div>
              <p className="text-xs font-medium text-glitch-text">{t("lens.cloudPrivate")}</p>
              <p className="text-[11px] text-glitch-muted">{t("lens.cloudPrivateHint")}</p>
            </div>
            <Switch
              aria-label={t("lens.cloudPrivate")}
              checked={s.cloud_for_private}
              disabled={save.isPending}
              onCheckedChange={(v) =>
                save.mutate({ lens_enabled: true, cloud_for_private: Boolean(v), consent_version: s.consent_version })
              }
            />
          </div>
          {s.budgets.ask_cap > 0 ? (
            <p className="text-[11px] text-glitch-muted">
              {t("lens.budget", { used: s.budgets.ask_used, cap: s.budgets.ask_cap })}
            </p>
          ) : null}
          <Button
            size="sm"
            variant="outline"
            className="w-full"
            disabled={save.isPending}
            onClick={() => setConfirmOff(true)}
          >
            {t("lens.disable")}
          </Button>
          <LensConfirm
            open={confirmOff}
            onOpenChange={setConfirmOff}
            title={t("lens.disable")}
            body={t("lens.disableConfirm")}
            confirmLabel={t("lens.disable")}
            onConfirm={() =>
              save.mutate({ lens_enabled: false, cloud_for_private: false, consent_version: s.consent_version })
            }
          />
          <LensActivity channelId={channelId} />
        </section>
      ) : null}
    </div>
  );
}

function EnableCard({ settings, pending, onEnable }: { settings: LensSettings; pending: boolean; onEnable: () => void }) {
  const t = useT();
  const [agreed, setAgreed] = useState(false);
  return (
    <section aria-labelledby="lens-intro" className="space-y-3 rounded-xl border border-glitch-border/60 bg-glitch-surface/30 p-3">
      <h3 id="lens-intro" className="text-sm font-semibold text-glitch-text">
        {t("lens.introTitle")}
      </h3>
      <p className="text-xs text-glitch-muted">{t("lens.introBody")}</p>
      <label className="flex items-start gap-2 text-xs text-glitch-text">
        <input type="checkbox" className={CHECKBOX} checked={agreed} onChange={(e) => setAgreed(e.target.checked)} />
        <span>{t("lens.consent", { version: settings.consent_version })}</span>
      </label>
      <Button size="sm" className="w-full" disabled={!agreed || pending} onClick={onEnable}>
        {pending ? <Loader2 className="size-4 animate-spin motion-reduce:animate-none" aria-hidden /> : null}
        {t("lens.enable")}
      </Button>
    </section>
  );
}

function SourceIcon({ kind }: { kind: LensSource["kind"] }) {
  const cls = "size-4 shrink-0 text-glitch-muted";
  if (kind === "GITHUB") return <IconBrandGithub className={cls} aria-hidden />;
  if (kind === "URL") return <Globe className={cls} aria-hidden />;
  return <FileText className={cls} aria-hidden />;
}

function Sources({ channelId, canManage }: { channelId: string; canManage: boolean }) {
  const t = useT();
  const f = useFormat();
  const queryClient = useQueryClient();
  const key = ["lens", channelId, "sources"] as const;
  const [removeId, setRemoveId] = useState<string | null>(null);
  const q = useInfiniteQuery({
    queryKey: key,
    initialPageParam: null as string | null,
    queryFn: ({ pageParam, signal }) => listLensSources(channelId, pageParam, signal),
    getNextPageParam: (last) => last.next_cursor ?? undefined,
    staleTime: 15_000,
    // Keep polling while a source is still moving between states.
    refetchInterval: (query) =>
      query.state.data?.pages.some((p) => p.items.some((x) => BUSY_STATES.has(x.state))) ? 15_000 : false,
  });
  const items = useMemo(() => (q.data?.pages ?? []).flatMap((p) => p.items), [q.data]);

  const remove = useMutation({
    mutationFn: removeLensBinding,
    onSuccess: () => {
      toast.success(t("lens.removed"));
      void queryClient.invalidateQueries({ queryKey: key });
      void queryClient.invalidateQueries({ queryKey: ["lens", channelId, "audit"] });
    },
    onError: (e) => toast.error(t(errKey(e))),
  });
  const sync = useMutation({
    mutationFn: syncLensBinding,
    onSuccess: () => {
      toast.success(t("lens.syncQueued"));
      void queryClient.invalidateQueries({ queryKey: key });
      void queryClient.invalidateQueries({ queryKey: ["lens", channelId, "audit"] });
    },
    onError: (e) => toast.error(t(errKey(e))),
  });

  return (
    <section aria-labelledby="lens-sources" className="space-y-2">
      <h3 id="lens-sources" className="text-[11px] font-semibold tracking-[0.06em] text-glitch-muted uppercase">
        {t("lens.sources")}
      </h3>
      {q.isError ? (
        <ErrorState compact title={t("lens.loadFailed")} onRetry={() => void q.refetch()} />
      ) : !q.data ? (
        <div className="h-16 animate-pulse rounded-lg bg-glitch-surface motion-reduce:animate-none" />
      ) : items.length === 0 ? (
        <div className="rounded-lg border border-dashed border-glitch-border/60 px-3 py-4 text-center">
          <p className="text-xs font-medium text-glitch-text">{t("lens.noSources")}</p>
          <p className="mt-0.5 text-[11px] text-glitch-muted">{t("lens.noSourcesHint")}</p>
        </div>
      ) : (
        <ul className="space-y-1.5">
          {items.map((src) => (
            <li key={src.id} className="rounded-lg border border-glitch-border/50 bg-glitch-surface/20 px-2.5 py-2">
              <div className="flex items-center gap-2">
                <SourceIcon kind={src.kind} />
                <span className="min-w-0 flex-1 truncate text-xs font-medium text-glitch-text" title={src.title}>
                  {src.kind === "ATTACHMENT" ? `${t("lens.files")} · ${src.artifacts}` : src.title}
                </span>
                <span
                  className={cn(
                    "shrink-0 rounded px-1.5 py-0.5 text-[10px]",
                    src.state === "ACTIVE" ? "bg-glitch-accent/15 text-glitch-accent" : "bg-glitch-surface text-glitch-muted",
                    src.state === "ERROR" && "text-glitch-text",
                  )}
                >
                  {t(`lens.state.${src.state}`)}
                </span>
              </div>
              <div className="mt-1 flex items-center gap-2 text-[10px] text-glitch-muted">
                <span>{t(`lens.kind.${src.kind}`)}</span>
                <span>·</span>
                <span>{t(src.sensitivity === "PRIVATE" ? "lens.private" : "lens.public")}</span>
                {src.last_synced_at ? (
                  <>
                    <span>·</span>
                    <time dateTime={src.last_synced_at}>{t("lens.lastSynced", { time: f.relative(src.last_synced_at) })}</time>
                  </>
                ) : null}
                {src.error_code ? (
                  <span className="truncate" title={src.error_code}>
                    · {t(sourceErrorKey(src.error_code))}
                  </span>
                ) : null}
                {canManage && src.kind !== "ATTACHMENT" && src.state !== "REMOVING" ? (
                  <span className="ml-auto flex shrink-0 gap-0.5">
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      className="h-6 w-6 p-0"
                      aria-label={t("lens.syncNow")}
                      disabled={sync.isPending}
                      onClick={() => sync.mutate(src.id)}
                    >
                      <RefreshCw className="size-3" aria-hidden />
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      className="h-6 w-6 p-0"
                      aria-label={t("lens.remove")}
                      disabled={remove.isPending}
                      onClick={() => setRemoveId(src.id)}
                    >
                      <Trash2 className="size-3" aria-hidden />
                    </Button>
                  </span>
                ) : null}
              </div>
            </li>
          ))}
        </ul>
      )}
      {q.hasNextPage ? (
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className="w-full text-xs"
          disabled={q.isFetchingNextPage}
          onClick={() => void q.fetchNextPage()}
        >
          {q.isFetchingNextPage ? <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" aria-hidden /> : null}
          {t("lens.loadMore")}
        </Button>
      ) : null}
      <LensConfirm
        open={removeId !== null}
        onOpenChange={(open) => !open && setRemoveId(null)}
        title={t("lens.remove")}
        body={t("lens.removeConfirm")}
        confirmLabel={t("lens.remove")}
        onConfirm={() => removeId && remove.mutate(removeId)}
      />
    </section>
  );
}

function GithubConnect({ channelId }: { channelId: string }) {
  const t = useT();
  const start = useMutation({
    mutationFn: () => startGithubConnect(channelId),
    onSuccess: ({ authorize_url }) => {
      if (!isGithubUrl(authorize_url)) {
        toast.error(t("lens.errors.unavailable"));
        return;
      }
      try {
        window.sessionStorage.setItem(RETURN_KEY, window.location.pathname);
      } catch {
        /* storage blocked: the picker falls back to /app */
      }
      window.location.assign(authorize_url);
    },
    onError: (e) => toast.error(t(errKey(e))),
  });
  return (
    <div className="space-y-1.5">
      <Button size="sm" variant="outline" className="w-full gap-2" disabled={start.isPending} onClick={() => start.mutate()}>
        {start.isPending ? (
          <Loader2 className="size-4 animate-spin motion-reduce:animate-none" aria-hidden />
        ) : (
          <IconBrandGithub className="size-4" aria-hidden />
        )}
        {t("lens.connectGithub")}
      </Button>
      <p className="text-[11px] text-glitch-muted">{t("lens.connectHint")}</p>
    </div>
  );
}

function AddUrl({ channelId }: { channelId: string }) {
  const t = useT();
  const queryClient = useQueryClient();
  const [url, setUrl] = useState("");
  const [agreed, setAgreed] = useState(false);
  const add = useMutation({
    mutationFn: () => addLensUrl(channelId, url.trim()),
    onSuccess: () => {
      toast.success(t("lens.urlAdded"));
      setUrl("");
      setAgreed(false);
      void queryClient.invalidateQueries({ queryKey: ["lens", channelId, "sources"] });
    },
    onError: (e) => toast.error(t(errKey(e))),
  });
  const valid = /^https:\/\/\S{4,2000}$/.test(url.trim());
  return (
    <form
      className="space-y-2"
      onSubmit={(e) => {
        e.preventDefault();
        if (valid && agreed) add.mutate();
      }}
    >
      <label htmlFor="lens-url" className="text-xs font-medium text-glitch-text">
        {t("lens.addUrl")}
      </label>
      <div className="flex gap-1.5">
        <Input
          id="lens-url"
          type="url"
          inputMode="url"
          autoComplete="off"
          aria-label={t("lens.urlLabel")}
          placeholder={t("lens.urlPlaceholder")}
          value={url}
          maxLength={2000}
          onChange={(e) => setUrl(e.target.value)}
          className="h-8 text-xs"
        />
        <Button type="submit" size="sm" disabled={!valid || !agreed || add.isPending} aria-label={t("lens.urlAdd")}>
          {add.isPending ? <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" aria-hidden /> : <Plus className="size-3.5" aria-hidden />}
        </Button>
      </div>
      <label className="flex items-start gap-2 text-[11px] text-glitch-muted">
        <input type="checkbox" className={CHECKBOX} checked={agreed} onChange={(e) => setAgreed(e.target.checked)} />
        <span>{t("lens.urlConsent")}</span>
      </label>
    </form>
  );
}
