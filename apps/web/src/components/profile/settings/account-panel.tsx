"use client";

import { useState } from "react";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  formatMemberSince,
  visibilityLabel,
} from "@/lib/profile/validation";
import { AccountDeletion } from "@/components/profile/settings/account-deletion";
import { isProfileLive } from "@/lib/profile/profile-client";
import { useProfileDemoStore } from "@/stores/profile-demo-store";

export function AccountPanel() {
  const identity = useProfileDemoStore((s) => s.baseline.identity);
  const history = useProfileDemoStore((s) => s.baseline.deletionHistory);
  const resetDemo = useProfileDemoStore((s) => s.resetDemo);
  const requestDeletionDemo = useProfileDemoStore((s) => s.requestDeletionDemo);
  const saving = useProfileDemoStore((s) => s.saving);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [demoNotice, setDemoNotice] = useState<string | null>(null);
  const live = isProfileLive();

  return (
    <div className="space-y-8">
      <section className="space-y-3">
        <h2 className="font-display text-base font-semibold text-glitch-text">
          Account overview
        </h2>
        <dl className="grid gap-3 text-sm sm:grid-cols-2">
          <div className="rounded-lg border border-glitch-border px-3 py-2">
            <dt className="text-xs text-glitch-muted">Status</dt>
            <dd className="text-glitch-text">{identity.status}</dd>
          </div>
          <div className="rounded-lg border border-glitch-border px-3 py-2">
            <dt className="text-xs text-glitch-muted">Member since</dt>
            <dd className="text-glitch-text">
              {formatMemberSince(identity.createdAt)}
            </dd>
          </div>
          <div className="rounded-lg border border-glitch-border px-3 py-2">
            <dt className="text-xs text-glitch-muted">Visibility</dt>
            <dd className="text-glitch-text">
              {visibilityLabel(identity.visibility)}
            </dd>
          </div>
          <div className="rounded-lg border border-glitch-border px-3 py-2">
            <dt className="text-xs text-glitch-muted">Handle</dt>
            <dd className="font-mono text-glitch-text">@{identity.handle}</dd>
          </div>
        </dl>
      </section>

      {!live && history.length > 0 ? (
        <section className="space-y-2">
          <h3 className="text-sm font-medium text-glitch-text">
            Deletion history (sample)
          </h3>
          <ul className="space-y-2 text-sm text-glitch-muted">
            {history.map((h) => (
              <li key={h.id}>
                {h.state} · requested {h.requestedAt}
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      {live ? <AccountDeletion /> : null}

      {live ? null : (
      <section className="space-y-3 rounded-xl border border-destructive/40 bg-destructive/5 p-4">
        <h2 className="font-display text-base font-semibold text-destructive">
          Danger zone
        </h2>
        <p className="text-sm text-glitch-muted">
          Delete your GLITCH account. The mock calls{" "}
          <code className="text-[11px]">POST /me/deletion-requests</code> with an
          Idempotency-Key — nothing is sent to a real Identity service.
        </p>
        <Button
          type="button"
          variant="destructive"
          onClick={() => setConfirmOpen(true)}
        >
          Delete your GLITCH account
        </Button>
        {demoNotice ? (
          <p className="text-sm text-glitch-accent" role="status">
            {demoNotice}
          </p>
        ) : null}
      </section>
      )}

      {live ? null : (
      <section className="space-y-2">
        <h3 className="text-sm font-medium text-glitch-text">Demo controls</h3>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={saving}
          onClick={() => void resetDemo()}
        >
          Reset sample profile
        </Button>
      </section>
      )}

      <Dialog open={confirmOpen} onOpenChange={setConfirmOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Confirm account deletion?</DialogTitle>
            <DialogDescription>
              A real request would enter a grace period (scheduled deletion),
              keep recovery options until purge, then anonymize identity data.
              Messaging and community content follow their own retention rules.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirmOpen(false)}>
              Cancel
            </Button>
            <Button
              variant="destructive"
              disabled={saving}
              onClick={() => {
                void (async () => {
                  const msg = await requestDeletionDemo();
                  setConfirmOpen(false);
                  setDemoNotice(msg);
                })();
              }}
            >
              Confirm (demo)
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
