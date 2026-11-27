"use client";

import { Check, Loader2, MessageCircle, Search, UserMinus, UserPlus, Users, X } from "lucide-react";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { UserAvatar } from "@/components/common/user-avatar";
import { Button } from "@/components/ui/button";
import { useFriendActions, useFriends, useFriendSummary, useOpenDM } from "@/hooks/social/use-social";
import { usePresence } from "@/hooks/use-presence";
import { useFormat, useLocale, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { socialApi } from "@/lib/social/client";
import { badgeLabel, matchesQuery, sortFriends, type Friend } from "@/lib/social/types";
import { cn } from "@/lib/utils";

type Tab = "online" | "all" | "pending" | "add";

/**
 * Friends home: online / all / pending (incoming first) / add by username.
 * Every action updates the lists at once (optimistic) and the realtime
 * stream keeps the other side in sync.
 */
export function FriendsView() {
  const t = useT();
  const summary = useFriendSummary();
  const incoming = summary.data?.incoming ?? 0;
  const [tab, setTab] = useState<Tab>(incoming > 0 ? "pending" : "online");

  const tabs: Array<[Tab, string]> = [
    ["online", t("social.tabOnline")],
    ["all", t("social.tabAll")],
    ["pending", t("social.tabPending")],
  ];

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <header className="flex h-14 shrink-0 items-center gap-3 border-b border-glitch-border/70 px-4">
        <Users className="size-5 text-glitch-muted" aria-hidden />
        <h1 className="font-display text-base font-semibold text-glitch-text">{t("social.friends")}</h1>
        <span className="mx-1 h-5 w-px bg-glitch-border" aria-hidden />
        <div role="tablist" aria-label={t("social.friends")} className="flex min-w-0 items-center gap-1 overflow-x-auto">
          {tabs.map(([key, label]) => (
            <button
              key={key}
              type="button"
              role="tab"
              aria-selected={tab === key}
              onClick={() => setTab(key)}
              className={cn(
                "relative flex h-8 shrink-0 items-center gap-1.5 rounded-md px-3 text-sm font-medium outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                tab === key ? "bg-glitch-surface text-glitch-text" : "text-glitch-muted hover:bg-glitch-surface/60 hover:text-glitch-text",
              )}
            >
              {label}
              {key === "pending" && incoming > 0 ? (
                <span className="min-w-4.5 rounded-full bg-glitch-danger px-1 text-[10px] leading-4.5 font-bold text-white">
                  {badgeLabel(incoming)}
                </span>
              ) : null}
            </button>
          ))}
          <button
            type="button"
            role="tab"
            aria-selected={tab === "add"}
            onClick={() => setTab("add")}
            className={cn(
              "h-8 shrink-0 rounded-md px-3 text-sm font-semibold outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
              tab === "add" ? "bg-transparent text-glitch-success" : "bg-glitch-success/90 text-white hover:bg-glitch-success",
            )}
          >
            {t("social.tabAdd")}
          </button>
        </div>
      </header>
      <div className="min-h-0 flex-1 overflow-y-auto">
        {tab === "add" ? <AddFriend /> : tab === "pending" ? <PendingList /> : <FriendList onlineOnly={tab === "online"} />}
      </div>
    </div>
  );
}

function SearchBox({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const t = useT();
  return (
    <label className="relative block">
      <span className="sr-only">{t("social.filterFriends")}</span>
      <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-glitch-muted" aria-hidden />
      <input
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={t("social.filterFriends")}
        className="h-10 w-full rounded-lg border border-glitch-border/70 bg-glitch-surface/40 pr-3 pl-9 text-sm outline-none placeholder:text-glitch-muted focus-visible:border-glitch-accent/60 focus-visible:ring-2 focus-visible:ring-glitch-accent/25"
      />
    </label>
  );
}

function ListSkeleton() {
  return (
    <ul className="mt-4 space-y-2" aria-hidden>
      {Array.from({ length: 5 }, (_, i) => (
        <li key={i} className="flex items-center gap-3 rounded-xl px-3 py-3">
          <span className="size-10 animate-pulse rounded-full bg-glitch-surface-2" />
          <span className="h-3 w-40 animate-pulse rounded bg-glitch-surface-2" />
        </li>
      ))}
    </ul>
  );
}

function EmptyState({ title, body }: { title: string; body?: string }) {
  return (
    <div className="grid place-items-center px-6 py-16 text-center">
      <div className="grid size-16 place-items-center rounded-2xl bg-glitch-surface/60 text-glitch-muted">
        <Users className="size-7" aria-hidden />
      </div>
      <p className="mt-4 font-display text-lg font-semibold text-glitch-text">{title}</p>
      {body ? <p className="mt-1 max-w-sm text-sm text-glitch-muted">{body}</p> : null}
    </div>
  );
}

function ErrorState({ onRetry }: { onRetry: () => void }) {
  const t = useT();
  return (
    <div className="grid place-items-center px-6 py-16 text-center">
      <p className="text-sm text-glitch-text">{t("social.loadFailed")}</p>
      <Button type="button" size="sm" variant="outline" className="mt-3" onClick={onRetry}>
        {t("common.retry")}
      </Button>
    </div>
  );
}

function FriendList({ onlineOnly }: { onlineOnly: boolean }) {
  const t = useT();
  const locale = useLocale();
  const friends = useFriends("accepted");
  const [q, setQ] = useState("");
  const list = friends.data ?? [];
  const presence = usePresence(list.slice(0, 100).map((f) => f.userId));
  const sorted = sortFriends(list, presence, locale);
  const shown = sorted.filter((f) => (!onlineOnly || presence[f.userId]) && matchesQuery(f.displayName, f.handle, q));

  return (
    <div className="mx-auto max-w-3xl px-4 py-4 sm:px-6">
      <SearchBox value={q} onChange={setQ} />
      {friends.isPending ? (
        <ListSkeleton />
      ) : friends.isError ? (
        <ErrorState onRetry={() => void friends.refetch()} />
      ) : list.length === 0 ? (
        <EmptyState title={t("social.noFriends")} body={t("social.noFriendsBody")} />
      ) : (
        <>
          <h2 className="mt-5 mb-2 px-1 text-[11px] font-bold tracking-wide text-glitch-muted uppercase">
            {onlineOnly ? t("social.onlineCount", { n: shown.length }) : t("social.allCount", { n: shown.length })}
          </h2>
          {shown.length === 0 ? (
            <p className="px-1 py-6 text-sm text-glitch-muted">{q ? t("social.noMatch", { q }) : t("social.noOnline")}</p>
          ) : (
            <ul className="divide-y divide-glitch-border/50 border-t border-glitch-border/50">
              {shown.map((f) => (
                <FriendRow key={f.userId} f={f} online={presence[f.userId]} />
              ))}
            </ul>
          )}
        </>
      )}
    </div>
  );
}

function RowShell({ f, online, sub, children }: { f: Friend; online?: boolean; sub: string; children: React.ReactNode }) {
  return (
    <li className="group flex items-center gap-3 rounded-xl px-2 py-2.5 transition-colors hover:bg-glitch-surface/50">
      <UserAvatar
        name={f.displayName}
        dicebearSeed={f.avatarSeed}
        size="md"
        status={online === undefined ? undefined : online ? "online" : "offline"}
      />
      <div className="min-w-0 flex-1">
        <p className="truncate text-sm font-semibold text-glitch-text">
          {f.displayName} <span className="font-mono text-[12px] font-normal text-glitch-muted">@{f.handle}</span>
        </p>
        <p className="truncate text-[12px] text-glitch-muted">{sub}</p>
      </div>
      <div className="flex shrink-0 items-center gap-1.5">{children}</div>
    </li>
  );
}

function IconAction({
  label,
  onClick,
  tone = "default",
  disabled,
  children,
}: {
  label: string;
  onClick: () => void;
  tone?: "default" | "success" | "danger";
  disabled?: boolean;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      aria-label={label}
      title={label}
      className={cn(
        "grid size-9 place-items-center rounded-full bg-glitch-surface text-glitch-muted outline-none transition-colors focus-visible:ring-2 focus-visible:ring-glitch-accent disabled:opacity-50",
        tone === "success" && "hover:bg-glitch-success/15 hover:text-glitch-success",
        tone === "danger" && "hover:bg-glitch-danger/15 hover:text-glitch-danger",
        tone === "default" && "hover:bg-glitch-surface-2 hover:text-glitch-text",
      )}
    >
      {children}
    </button>
  );
}

function FriendRow({ f, online }: { f: Friend; online?: boolean }) {
  const t = useT();
  const fmt = useFormat();
  const openDM = useOpenDM();
  const { remove } = useFriendActions();
  const [confirm, setConfirm] = useState(false);
  return (
    <RowShell
      f={f}
      online={online}
      sub={online === undefined ? t("social.friendsSince", { date: fmt.date(f.since) }) : t(online ? "common.online" : "common.offline")}
    >
      {confirm ? (
        <>
          <span className="hidden max-w-56 text-[12px] text-glitch-muted sm:block">{t("social.unfriendConfirm", { name: f.displayName })}</span>
          <Button type="button" size="sm" variant="destructive" onClick={() => remove.mutate(f.userId)}>
            {t("social.unfriend")}
          </Button>
          <Button type="button" size="sm" variant="ghost" onClick={() => setConfirm(false)}>
            {t("common.cancel")}
          </Button>
        </>
      ) : (
        <>
          <IconAction label={t("social.message")} onClick={() => openDM.mutate(f.userId)} disabled={openDM.isPending}>
            {openDM.isPending ? <Loader2 className="size-4 motion-safe:animate-spin" /> : <MessageCircle className="size-4" />}
          </IconAction>
          <IconAction label={t("social.unfriend")} tone="danger" onClick={() => setConfirm(true)}>
            <UserMinus className="size-4" />
          </IconAction>
        </>
      )}
    </RowShell>
  );
}

function PendingList() {
  const t = useT();
  const incoming = useFriends("incoming");
  const outgoing = useFriends("outgoing");
  const { accept, remove } = useFriendActions();
  const [q, setQ] = useState("");
  const inList = (incoming.data ?? []).filter((f) => matchesQuery(f.displayName, f.handle, q));
  const outList = (outgoing.data ?? []).filter((f) => matchesQuery(f.displayName, f.handle, q));
  const pending = incoming.isPending || outgoing.isPending;

  return (
    <div className="mx-auto max-w-3xl px-4 py-4 sm:px-6">
      <SearchBox value={q} onChange={setQ} />
      {pending ? (
        <ListSkeleton />
      ) : incoming.isError || outgoing.isError ? (
        <ErrorState onRetry={() => void Promise.all([incoming.refetch(), outgoing.refetch()])} />
      ) : inList.length + outList.length === 0 ? (
        <EmptyState title={t("social.noPending")} />
      ) : (
        <>
          {inList.length > 0 ? (
            <section>
              <h2 className="mt-5 mb-2 px-1 text-[11px] font-bold tracking-wide text-glitch-muted uppercase">
                {t("social.incomingCount", { n: inList.length })}
              </h2>
              <ul className="divide-y divide-glitch-border/50 border-t border-glitch-border/50">
                {inList.map((f) => (
                  <RowShell key={f.userId} f={f} sub={t("social.incomingLabel")}>
                    <IconAction label={t("social.accept")} tone="success" onClick={() => accept.mutate(f.userId)}>
                      <Check className="size-4" />
                    </IconAction>
                    <IconAction label={t("social.decline")} tone="danger" onClick={() => remove.mutate(f.userId)}>
                      <X className="size-4" />
                    </IconAction>
                  </RowShell>
                ))}
              </ul>
            </section>
          ) : null}
          {outList.length > 0 ? (
            <section>
              <h2 className="mt-6 mb-2 px-1 text-[11px] font-bold tracking-wide text-glitch-muted uppercase">
                {t("social.outgoingCount", { n: outList.length })}
              </h2>
              <ul className="divide-y divide-glitch-border/50 border-t border-glitch-border/50">
                {outList.map((f) => (
                  <RowShell key={f.userId} f={f} sub={t("social.outgoingLabel")}>
                    <IconAction label={t("social.cancelRequest")} tone="danger" onClick={() => remove.mutate(f.userId)}>
                      <X className="size-4" />
                    </IconAction>
                  </RowShell>
                ))}
              </ul>
            </section>
          ) : null}
        </>
      )}
    </div>
  );
}

function AddFriend() {
  const t = useT();
  const qc = useQueryClient();
  const [handle, setHandle] = useState("");
  const [state, setState] = useState<{ kind: "idle" | "busy" | "ok" | "error"; text?: string }>({ kind: "idle" });

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const h = handle.trim().replace(/^@/, "");
    if (!h) return;
    setState({ kind: "busy" });
    try {
      const res = await socialApi.requestByHandle(h);
      setState({ kind: "ok", text: res.outcome === "ACCEPTED" || res.outcome === "ALREADY_FRIENDS" ? t("social.nowFriends") : t("social.requestSent") });
      setHandle("");
    } catch (err) {
      const e = err instanceof BffError ? err : null;
      const text =
        e?.status === 404
          ? t("social.addFriendNotFound")
          : e?.status === 400
            ? t("social.addFriendSelf")
            : e?.code === "friend_request_unavailable"
              ? t("social.errUnavailable")
              : e?.code === "too_many_pending"
                ? t("social.errTooMany")
                : t("social.errGeneric");
      setState({ kind: "error", text });
    } finally {
      void qc.invalidateQueries({ queryKey: ["social"] });
    }
  }

  return (
    <div className="mx-auto max-w-3xl px-4 py-6 sm:px-6">
      <h2 className="font-display text-lg font-semibold text-glitch-text">{t("social.addFriendTitle")}</h2>
      <p className="mt-1 text-sm text-glitch-muted">{t("social.addFriendBody")}</p>
      <form
        onSubmit={(e) => void submit(e)}
        className={cn(
          "mt-4 flex items-center gap-2 rounded-xl border bg-glitch-surface/40 p-1.5 pl-4 transition-colors focus-within:border-glitch-accent/60",
          state.kind === "error" ? "border-glitch-danger/70" : state.kind === "ok" ? "border-glitch-success/70" : "border-glitch-border/70",
        )}
      >
        <UserPlus className="size-4 shrink-0 text-glitch-muted" aria-hidden />
        <label className="min-w-0 flex-1">
          <span className="sr-only">{t("social.addFriendPlaceholder")}</span>
          <input
            value={handle}
            onChange={(e) => {
              setHandle(e.target.value);
              if (state.kind !== "busy") setState({ kind: "idle" });
            }}
            placeholder={t("social.addFriendPlaceholder")}
            autoComplete="off"
            spellCheck={false}
            className="h-9 w-full bg-transparent text-sm text-glitch-text outline-none placeholder:text-glitch-muted"
          />
        </label>
        <Button
          type="submit"
          size="sm"
          disabled={!handle.trim() || state.kind === "busy"}
          className="bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90"
        >
          {state.kind === "busy" ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : null}
          {t("social.addFriendSend")}
        </Button>
      </form>
      {state.text ? (
        <p className={cn("mt-2 text-[13px]", state.kind === "ok" ? "text-glitch-success" : "text-glitch-danger")} role="status">
          {state.text}
        </p>
      ) : null}
    </div>
  );
}
