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
import { PROFILE_BLOCK_CANDIDATES } from "@/data/profile/fixtures";
import { formatShortDate } from "@/lib/profile/validation";
import { useProfileDemoStore } from "@/stores/profile-demo-store";

export function BlockedUsersPanel() {
  const blocked = useProfileDemoStore((s) => s.draft.blockedUsers);
  const blockUser = useProfileDemoStore((s) => s.blockUser);
  const unblockUser = useProfileDemoStore((s) => s.unblockUser);
  const selfId = useProfileDemoStore((s) => s.draft.identity.id);
  const [query, setQuery] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [pendingUnblock, setPendingUnblock] = useState<string | null>(null);

  const visible = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return blocked;
    return blocked.filter(
      (b) =>
        b.displayName.toLowerCase().includes(q) ||
        b.handle.toLowerCase().includes(q),
    );
  }, [blocked, query]);

  const available = PROFILE_BLOCK_CANDIDATES.filter(
    (c) => c.id !== selfId && !blocked.some((b) => b.id === c.id),
  );

  async function tryBlock(id: string) {
    const result = await blockUser(id);
    if (!result.ok) {
      setError(result.error);
      return;
    }
    setError(null);
  }

  return (
    <div className="space-y-6">
      <div>
        <h2 className="font-display text-base font-semibold text-glitch-text">
          Blocked people
        </h2>
        <p className="mt-1 text-sm text-glitch-muted">
          Backed by mock Identity{" "}
          <code className="text-[11px]">POST/DELETE /me/blocks</code> — does not
          affect real messages or communities.
        </p>
      </div>

      <Input
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        placeholder="Search blocked people…"
        aria-label="Search blocked people"
        className="max-w-sm"
      />

      {visible.length === 0 ? (
        <p className="rounded-lg border border-dashed border-glitch-border px-4 py-8 text-center text-sm text-glitch-muted">
          {blocked.length === 0
            ? "No one is blocked. People you block will appear here."
            : "No blocked people match that search."}
        </p>
      ) : (
        <ul className="divide-y divide-glitch-border/60 rounded-xl border border-glitch-border">
          {visible.map((b) => (
            <li
              key={b.id}
              className="flex flex-wrap items-center justify-between gap-3 px-4 py-3"
            >
              <div className="flex items-center gap-3">
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src={b.avatarUrl}
                  alt=""
                  className="size-10 rounded-full ring-1 ring-glitch-border"
                />
                <div>
                  <p className="text-sm font-medium text-glitch-text">
                    {b.displayName}
                  </p>
                  <p className="font-mono text-xs text-glitch-muted">
                    @{b.handle}
                  </p>
                  <p className="text-xs text-glitch-muted">
                    Blocked {formatShortDate(b.blockedAt)}
                    {b.expiresAt
                      ? ` · expires ${formatShortDate(b.expiresAt)}`
                      : ""}
                  </p>
                </div>
              </div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => setPendingUnblock(b.id)}
              >
                Unblock
              </Button>
            </li>
          ))}
        </ul>
      )}

      {available.length > 0 ? (
        <section className="space-y-3">
          <h3 className="text-sm font-medium text-glitch-text">
            Block someone (sample directory)
          </h3>
          <ul className="space-y-2">
            {available.map((c) => (
              <li
                key={c.id}
                className="flex items-center justify-between gap-3 rounded-lg border border-glitch-border/80 px-3 py-2"
              >
                <div className="flex items-center gap-2">
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    src={c.avatarUrl}
                    alt=""
                    className="size-8 rounded-full"
                  />
                  <div>
                    <p className="text-sm text-glitch-text">{c.displayName}</p>
                    <p className="font-mono text-xs text-glitch-muted">
                      @{c.handle}
                    </p>
                  </div>
                </div>
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  onClick={() => void tryBlock(c.id)}
                >
                  Block
                </Button>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      {error ? (
        <p className="text-sm text-destructive" role="alert">
          {error}
        </p>
      ) : null}

      <Dialog
        open={pendingUnblock !== null}
        onOpenChange={(open) => !open && setPendingUnblock(null)}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Unblock this person?</DialogTitle>
            <DialogDescription>
              They will be removed from your local blocked list. No real
              messaging ACLs change in this preview.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setPendingUnblock(null)}>
              Cancel
            </Button>
            <Button
              onClick={() => {
                if (pendingUnblock) void unblockUser(pendingUnblock);
                setPendingUnblock(null);
              }}
            >
              Unblock
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
