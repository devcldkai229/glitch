"use client";

import { useMemo, useState } from "react";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { useFormat, useT } from "@/i18n/provider";
import { useProfileStore } from "@/stores/profile-store";

export function BlockedUsersPanel() {
  const blocked = useProfileStore((s) => s.draft.blockedUsers);
  const unblockUser = useProfileStore((s) => s.unblockUser);
  const saving = useProfileStore((s) => s.saving);
  const [query, setQuery] = useState("");
  const [pendingUnblock, setPendingUnblock] = useState<{ id: string; name: string } | null>(null);
  const t = useT();
  const fmt = useFormat();

  const visible = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return blocked;
    return blocked.filter(
      (b) => b.displayName.toLowerCase().includes(q) || b.handle.toLowerCase().includes(q),
    );
  }, [blocked, query]);

  return (
    <div className="space-y-6">
      <div>
        <h2 className="font-display text-base font-semibold text-glitch-text">
          {t("profileSettings.blocked.title")}
        </h2>
        <p className="mt-1 text-sm text-glitch-muted">{t("profileSettings.blocked.subtitle")}</p>
      </div>

      {blocked.length > 0 ? (
        <Input
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={t("profileSettings.blocked.search")}
          aria-label={t("profileSettings.blocked.search")}
          className="max-w-sm"
        />
      ) : null}

      {visible.length === 0 ? (
        <p className="rounded-lg border border-dashed border-glitch-border px-4 py-8 text-center text-sm text-glitch-muted">
          {blocked.length === 0 ? t("profileSettings.blocked.empty") : t("profileSettings.blocked.noMatch")}
        </p>
      ) : (
        <ul className="divide-y divide-glitch-border/60 rounded-xl border border-glitch-border">
          {visible.map((b) => (
            <li key={b.id} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
              <div className="flex items-center gap-3">
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src={b.avatarUrl} alt="" className="size-10 rounded-full ring-1 ring-glitch-border" />
                <div>
                  <p className="text-sm font-medium text-glitch-text">{b.displayName}</p>
                  <p className="font-mono text-xs text-glitch-muted">@{b.handle}</p>
                  <p className="text-xs text-glitch-muted">
                    {t("profileSettings.blocked.blockedOn", { date: fmt.date(b.blockedAt) })}
                    {b.expiresAt ? ` · ${t("profileSettings.blocked.expires", { date: fmt.date(b.expiresAt) })}` : ""}
                  </p>
                </div>
              </div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={saving}
                onClick={() => setPendingUnblock({ id: b.id, name: b.displayName })}
              >
                {t("profileSettings.blocked.unblock")}
              </Button>
            </li>
          ))}
        </ul>
      )}

      <Dialog open={pendingUnblock !== null} onOpenChange={(open) => !open && setPendingUnblock(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {t("profileSettings.blocked.confirmTitle", { name: pendingUnblock?.name ?? "" })}
            </DialogTitle>
            <DialogDescription>{t("profileSettings.blocked.confirmBody")}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setPendingUnblock(null)}>
              {t("common.cancel")}
            </Button>
            <Button
              onClick={() => {
                if (pendingUnblock) void unblockUser(pendingUnblock.id);
                setPendingUnblock(null);
              }}
            >
              {t("profileSettings.blocked.unblock")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
