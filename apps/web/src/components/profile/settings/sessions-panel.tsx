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
import type { SessionAudit } from "@/data/profile/types";
import { formatShortDate } from "@/lib/profile/validation";
import { useShell } from "@/components/app-shell/shell-context";
import { useProfileDemoStore } from "@/stores/profile-demo-store";

export function SessionsPanel() {
  const sessions = useProfileDemoStore((s) => s.draft.sessions);
  const { showNotice } = useShell();
  const [detail, setDetail] = useState<SessionAudit | null>(null);

  return (
    <div className="space-y-6">
      <div>
        <h2 className="font-display text-base font-semibold text-glitch-text">
          Sessions &amp; security
        </h2>
        <p className="mt-1 text-sm text-glitch-muted">
          Sessions from Identity audit list when live. Revoke is not available
          yet (Identity has no session-revoke write API). No IP addresses,
          hashes, or tokens are shown.
        </p>
      </div>

      <ul className="divide-y divide-glitch-border/60 rounded-xl border border-glitch-border">
        {sessions.map((s) => (
          <li
            key={s.id}
            className="flex flex-wrap items-center justify-between gap-3 px-4 py-3"
          >
            <div>
              <p className="text-sm font-medium text-glitch-text">
                {s.deviceLabel}
                {s.isCurrent ? (
                  <span className="ml-2 rounded-full bg-glitch-accent/15 px-2 py-0.5 text-[10px] font-medium text-glitch-accent">
                    Current
                  </span>
                ) : null}
              </p>
              <p className="text-xs text-glitch-muted">
                Started {formatShortDate(s.startedAt)} · Last active{" "}
                {formatShortDate(s.lastActivityAt)} · {s.status}
              </p>
            </div>
            <div className="flex gap-2">
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={() => setDetail(s)}
              >
                Details
              </Button>
              {!s.isCurrent && s.status === "ACTIVE" ? (
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  onClick={() =>
                    showNotice(
                      "Not available",
                      "Identity does not expose session revoke yet. Sign out ends this browser session only.",
                    )
                  }
                >
                  Revoke
                </Button>
              ) : null}
            </div>
          </li>
        ))}
      </ul>

      <p className="text-xs text-glitch-muted">
        Password changes use your real auth provider when signed in. Sign out
        from the account menu — this page does not invent password success
        flows.
      </p>

      <Dialog open={detail !== null} onOpenChange={(o) => !o && setDetail(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{detail?.deviceLabel}</DialogTitle>
            <DialogDescription>
              Session metadata available in this preview.
            </DialogDescription>
          </DialogHeader>
          {detail ? (
            <dl className="space-y-2 text-sm">
              <div className="flex justify-between gap-4">
                <dt className="text-glitch-muted">Status</dt>
                <dd className="text-glitch-text">{detail.status}</dd>
              </div>
              <div className="flex justify-between gap-4">
                <dt className="text-glitch-muted">Started</dt>
                <dd className="text-glitch-text">
                  {formatShortDate(detail.startedAt)}
                </dd>
              </div>
              <div className="flex justify-between gap-4">
                <dt className="text-glitch-muted">Last activity</dt>
                <dd className="text-glitch-text">
                  {formatShortDate(detail.lastActivityAt)}
                </dd>
              </div>
              <div className="flex justify-between gap-4">
                <dt className="text-glitch-muted">Current device</dt>
                <dd className="text-glitch-text">
                  {detail.isCurrent ? "Yes" : "No"}
                </dd>
              </div>
            </dl>
          ) : null}
          <DialogFooter>
            <Button onClick={() => setDetail(null)}>Close</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
