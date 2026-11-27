"use client";

import { Loader2, Search } from "lucide-react";
import { useState } from "react";

import { UserAvatar } from "@/components/common/user-avatar";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { useFriends, useOpenDM } from "@/hooks/social/use-social";
import { usePresence } from "@/hooks/use-presence";
import { useLocale, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { socialApi } from "@/lib/social/client";
import { matchesQuery, sortFriends } from "@/lib/social/types";

/** Pick a friend (or type @username) to open a conversation. */
export function NewDMDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const t = useT();
  const locale = useLocale();
  const friends = useFriends("accepted", open);
  const openDM = useOpenDM();
  const [q, setQ] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [resolving, setResolving] = useState(false);
  const list = friends.data ?? [];
  const presence = usePresence(open ? list.slice(0, 100).map((f) => f.userId) : []);
  const shown = sortFriends(list, presence, locale).filter((f) => matchesQuery(f.displayName, f.handle, q.replace(/^@/, "")));
  const busy = openDM.isPending || resolving;

  function start(userId: string) {
    openDM.mutate(userId, { onSuccess: () => onOpenChange(false) });
  }

  async function byHandle() {
    const handle = q.trim().replace(/^@/, "");
    if (!handle) return;
    if (shown.length === 1) return start(shown[0].userId);
    setError(null);
    setResolving(true);
    try {
      const u = await socialApi.byHandle(handle);
      start(u.id);
    } catch (err) {
      setError(err instanceof BffError && (err.status === 404 || err.status === 400) ? t("social.addFriendNotFound") : t("social.errGeneric"));
    } finally {
      setResolving(false);
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        onOpenChange(o);
        if (!o) {
          setQ("");
          setError(null);
        }
      }}
    >
      <DialogContent className="gap-0 p-0 sm:max-w-md">
        <div className="p-5 pb-3">
          <DialogTitle className="font-display text-lg">{t("social.pickTitle")}</DialogTitle>
          <DialogDescription className="mt-1 text-sm text-glitch-muted">{t("social.pickBody")}</DialogDescription>
          <label className="relative mt-4 block">
            <span className="sr-only">{t("social.pickSearch")}</span>
            <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-glitch-muted" aria-hidden />
            <input
              autoFocus
              value={q}
              onChange={(e) => {
                setQ(e.target.value);
                setError(null);
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  void byHandle();
                }
              }}
              placeholder={t("social.pickSearch")}
              className="h-10 w-full rounded-lg border border-glitch-border/70 bg-glitch-bg pr-9 pl-9 text-sm outline-none placeholder:text-glitch-muted focus-visible:border-glitch-accent/60 focus-visible:ring-2 focus-visible:ring-glitch-accent/25"
            />
            {busy ? (
              <Loader2 className="absolute top-1/2 right-3 size-4 -translate-y-1/2 text-glitch-muted motion-safe:animate-spin" aria-hidden />
            ) : null}
          </label>
          {error ? (
            <p className="mt-2 text-[13px] text-glitch-danger" role="alert">
              {error}
            </p>
          ) : null}
        </div>
        <ul className="max-h-80 overflow-y-auto border-t border-glitch-border/60 p-2" aria-busy={friends.isPending}>
          {friends.isPending ? (
            <li className="px-3 py-6 text-center text-sm text-glitch-muted">{t("social.loadingMessages")}</li>
          ) : shown.length === 0 ? (
            <li className="px-3 py-6 text-center text-sm text-glitch-muted">
              {q.trim() ? t("social.pickNone", { q: q.trim().replace(/^@/, "") }) : t("social.noFriendsBody")}
            </li>
          ) : (
            shown.map((f) => (
              <li key={f.userId}>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => start(f.userId)}
                  className="flex w-full items-center gap-3 rounded-lg px-3 py-2 text-left outline-none hover:bg-glitch-surface-2 focus-visible:ring-2 focus-visible:ring-glitch-accent disabled:opacity-60"
                >
                  <UserAvatar
                    name={f.displayName}
                    dicebearSeed={f.avatarSeed}
                    size="sm"
                    status={presence[f.userId] === undefined ? undefined : presence[f.userId] ? "online" : "offline"}
                  />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-medium text-glitch-text">{f.displayName}</span>
                    <span className="block truncate font-mono text-[12px] text-glitch-muted">@{f.handle}</span>
                  </span>
                </button>
              </li>
            ))
          )}
        </ul>
      </DialogContent>
    </Dialog>
  );
}
