"use client";

import { Clock, MessageSquareOff, Shield, ShieldCheck, Timer, UserX } from "lucide-react";
import { toast } from "sonner";

import { UserAvatar } from "@/components/common/user-avatar";
import { Skeleton } from "@/components/ui/skeleton";
import { useProfileRefs } from "@/hooks/live/use-engagement";
import { useModerate, useModeration, useSetModerator, type Restriction } from "@/hooks/live/use-live";
import { useFormat, useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";

const SLOW = [0, 5, 10, 30, 60, 120] as const;
const BTN =
  "rounded-lg px-2.5 py-1 text-xs font-medium outline-none ring-1 ring-glitch-border transition hover:bg-glitch-surface-2 focus-visible:ring-2 focus-visible:ring-glitch-accent disabled:opacity-50";

/**
 * The host's moderation panel (GL-ADR-045 / 048): slow mode, the moderators
 * the host appointed (removable), and every restricted viewer with a way to
 * lift it. Per-message actions live in the chat line menu.
 */
export function ModerationPanel({ broadcastId, live }: { broadcastId: string; live: boolean }) {
  const t = useT();
  const fmt = useFormat();
  const q = useModeration(broadcastId, live);
  const act = useModerate(broadcastId);
  const setMod = useSetModerator(broadcastId);
  const st = q.data;
  const ids = [...(st?.moderators ?? []), ...(st?.restricted ?? []).map((r) => r.user_id)];
  const refs = useProfileRefs(ids);
  const name = (id: string) => refs.data?.[id]?.displayName ?? "…";
  const failed = () => toast.error(t("live.chat.moderateFailed"));

  if (!live) return null;
  const restrictedLabel = (r: Restriction) =>
    r.action === "TIMEOUT_CHAT" && r.until
      ? t("live.chat.restrictedTimeout", { time: fmt.date(r.until, { timeStyle: "short" }) })
      : r.kind === "WATCH"
        ? t("live.chat.restrictedWatch")
        : t("live.chat.restrictedBan");

  return (
    <section className="space-y-4 rounded-2xl border border-glitch-border bg-glitch-surface p-4" aria-labelledby="mod-panel-title" data-testid="moderation-panel">
      <div>
        <h2 id="mod-panel-title" className="flex items-center gap-2 font-display text-base font-semibold text-glitch-text">
          <ShieldCheck className="size-4 text-emerald-300" aria-hidden /> {t("live.chat.panel")}
        </h2>
        <p className="text-xs text-glitch-muted">{t("live.chat.panelBody")}</p>
      </div>
      {q.isPending ? (
        <Skeleton className="h-24 w-full rounded-xl" />
      ) : !st ? null : (
        <>
          <div className="space-y-2">
            <p className="flex items-center gap-1.5 text-sm font-medium text-glitch-text">
              <Timer className="size-4 text-glitch-muted" aria-hidden /> {t("live.chat.slowMode")}
            </p>
            <div role="radiogroup" aria-label={t("live.chat.slowMode")} className="flex flex-wrap gap-1.5">
              {SLOW.map((s) => (
                <button
                  key={s}
                  type="button"
                  role="radio"
                  aria-checked={st.slow_mode_seconds === s}
                  disabled={act.isPending}
                  onClick={() => act.mutate({ action: "SLOW_MODE", seconds: s }, { onError: failed })}
                  className={cn(BTN, st.slow_mode_seconds === s && "bg-glitch-text text-glitch-bg ring-glitch-text hover:bg-glitch-text")}
                  data-testid={`slow-${s}`}
                >
                  {s === 0 ? t("live.chat.slowOff") : `${s}s`}
                </button>
              ))}
            </div>
            {st.slow_mode_seconds > 0 ? <p className="text-xs text-glitch-muted">{t("live.chat.slowEvery", { n: st.slow_mode_seconds })}</p> : null}
          </div>

          <div className="space-y-2">
            <p className="flex items-center gap-1.5 text-sm font-medium text-glitch-text">
              <Shield className="size-4 text-glitch-muted" aria-hidden /> {t("live.chat.moderators")}
            </p>
            {st.moderators.length === 0 ? (
              <p className="text-xs text-glitch-muted">{t("live.chat.noModerators")}</p>
            ) : (
              <ul className="space-y-1.5">
                {st.moderators.map((id) => (
                  <li key={id} className="flex items-center gap-2" data-testid="moderator-row">
                    <UserAvatar name={name(id)} dicebearSeed={refs.data?.[id]?.avatarSeed ?? null} size="sm" />
                    <span className="min-w-0 flex-1 truncate text-sm text-glitch-text">{name(id)}</span>
                    <button
                      type="button"
                      className={BTN}
                      disabled={setMod.isPending}
                      onClick={() =>
                        setMod.mutate({ user_id: id, active: false }, { onSuccess: () => toast.success(t("live.chat.modRemoved", { name: name(id) })), onError: failed })
                      }
                    >
                      {t("live.chat.removeMod")}
                    </button>
                  </li>
                ))}
              </ul>
            )}
            <p className="text-[11px] text-glitch-muted">{t("live.chat.modsCanAlso")}</p>
          </div>

          <div className="space-y-2">
            <p className="flex items-center gap-1.5 text-sm font-medium text-glitch-text">
              <MessageSquareOff className="size-4 text-glitch-muted" aria-hidden /> {t("live.chat.restricted")}
            </p>
            {st.restricted.length === 0 ? (
              <p className="text-xs text-glitch-muted">{t("live.chat.noRestricted")}</p>
            ) : (
              <ul className="space-y-1.5">
                {st.restricted.map((r) => (
                  <li key={`${r.user_id}-${r.kind}`} className="flex items-center gap-2" data-testid="restricted-row" data-action={r.action}>
                    <UserAvatar name={name(r.user_id)} dicebearSeed={refs.data?.[r.user_id]?.avatarSeed ?? null} size="sm" />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm text-glitch-text">{name(r.user_id)}</span>
                      <span className="flex items-center gap-1 text-xs text-glitch-muted">
                        {r.kind === "WATCH" ? <UserX className="size-3" aria-hidden /> : <Clock className="size-3" aria-hidden />}
                        {restrictedLabel(r)}
                      </span>
                    </span>
                    <button
                      type="button"
                      className={BTN}
                      disabled={act.isPending}
                      onClick={() =>
                        act.mutate(
                          { action: r.kind === "WATCH" ? "UNBAN_WATCH" : "UNBAN_CHAT", user_id: r.user_id },
                          { onSuccess: () => toast.success(t(r.kind === "WATCH" ? "live.chat.liftRemoval" : "live.chat.unbanChat")), onError: failed },
                        )
                      }
                      data-testid="restricted-lift"
                    >
                      {t("live.chat.lift")}
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </>
      )}
    </section>
  );
}
