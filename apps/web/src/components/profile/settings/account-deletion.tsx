"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, Loader2 } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { toast } from "sonner";

import { Button, buttonVariants } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { newIdempotencyKey } from "@/hooks/use-community-access-token";
import { useFormat, useT } from "@/i18n/provider";
import { bffFetch, BffError } from "@/lib/bff/client";
import { bffKeys } from "@/lib/bff/query-keys";

export type DeletionRequestWire = { id: string; state: string; scheduled_for?: string; requested_at: string };
type Owned = { id: string; slug: string; name: string };

export const deletionKey = ["identity", "deletion-request"] as const;

/** The open deletion request, or null (404 means none). */
export function useDeletionRequest(enabled = true) {
  return useQuery({
    queryKey: deletionKey,
    queryFn: async () => {
      try {
        return await bffFetch<DeletionRequestWire>("/api/gw/identity/me/deletion-request");
      } catch (err) {
        if (err instanceof BffError && err.status === 404) return null;
        throw err;
      }
    },
    enabled,
    staleTime: 60_000,
  });
}

/** Cancels the open request during the grace period. */
export function useCancelDeletion() {
  const t = useT();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => bffFetch<DeletionRequestWire>("/api/gw/identity/me/deletion-request", { method: "DELETE" }),
    onSuccess: () => {
      toast.success(t("deletion.cancelled"));
      void qc.invalidateQueries({ queryKey: deletionKey });
      void qc.invalidateQueries({ queryKey: bffKeys.shell });
    },
    onError: (err) => toast.error(err instanceof BffError && err.code === "deletion_in_progress" ? t("deletion.inProgress") : t("common.somethingWrong")),
  });
}

/** Danger zone: schedule deletion (refused while owning communities) or cancel it. */
export function AccountDeletion() {
  const t = useT();
  const fmt = useFormat();
  const qc = useQueryClient();
  const current = useDeletionRequest();
  const cancel = useCancelDeletion();
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [owned, setOwned] = useState<Owned[] | null>(null);
  const [idemKey] = useState(newIdempotencyKey);
  const request = useMutation({
    mutationFn: () =>
      bffFetch<DeletionRequestWire>("/api/gw/identity/me/deletion-requests", {
        method: "POST",
        headers: { "Idempotency-Key": idemKey },
        body: {},
      }),
    onSuccess: () => {
      setConfirmOpen(false);
      void qc.invalidateQueries({ queryKey: deletionKey });
      void qc.invalidateQueries({ queryKey: bffKeys.shell });
    },
    onError: (err) => {
      if (err instanceof BffError && err.code === "owns_communities") {
        setConfirmOpen(false);
        setOwned((err.details.communities as Owned[] | undefined) ?? []);
        return;
      }
      toast.error(err instanceof BffError && err.status === 503 ? t("deletion.unavailable") : t("common.somethingWrong"));
    },
  });
  const open = current.data;
  const scheduled = open?.state === "SCHEDULED" || open?.state === "REQUESTED";

  return (
    <section className="space-y-3 rounded-xl border border-destructive/40 bg-destructive/5 p-4" aria-labelledby="delete-h">
      <h2 id="delete-h" className="font-display text-base font-semibold text-destructive">
        {t("deletion.title")}
      </h2>
      {open ? (
        <>
          <p className="text-sm text-glitch-text">
            {scheduled && open.scheduled_for ? t("deletion.scheduledBanner", { date: fmt.date(open.scheduled_for) }) : t("deletion.inProgress")}
          </p>
          {scheduled ? (
            <Button variant="outline" onClick={() => cancel.mutate()} disabled={cancel.isPending}>
              {cancel.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
              {cancel.isPending ? t("deletion.cancelling") : t("deletion.cancel")}
            </Button>
          ) : null}
        </>
      ) : (
        <>
          <p className="text-sm text-glitch-muted">{t("deletion.warning")}</p>
          <Button variant="destructive" onClick={() => setConfirmOpen(true)} disabled={current.isPending}>
            {t("deletion.request")}
          </Button>
        </>
      )}

      {owned ? (
        <div className="space-y-2 rounded-lg border border-glitch-warning/40 bg-glitch-warning/10 p-3" role="alert">
          <p className="flex items-center gap-2 text-sm font-medium text-glitch-text">
            <AlertTriangle className="size-4 text-glitch-warning" aria-hidden /> {t("deletion.ownsTitle")}
          </p>
          <p className="text-sm text-glitch-muted">{t("deletion.ownsBody")}</p>
          <ul className="space-y-1.5">
            {owned.map((c) => (
              <li key={c.id} className="flex items-center justify-between gap-3 text-sm">
                <span className="truncate text-glitch-text">{c.name}</span>
                <Link href={`/app/communities/${c.slug}/settings`} className={buttonVariants({ size: "sm", variant: "outline" })}>
                  {t("deletion.manage")}
                </Link>
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      <Dialog open={confirmOpen} onOpenChange={setConfirmOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("deletion.confirmTitle")}</DialogTitle>
            <DialogDescription>{t("deletion.confirmBody")}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirmOpen(false)}>
              {t("common.cancel")}
            </Button>
            <Button variant="destructive" disabled={request.isPending} onClick={() => request.mutate()}>
              {request.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
              {request.isPending ? t("deletion.requesting") : t("deletion.confirmCta")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  );
}

/** App-wide banner while a deletion is scheduled, with a one-click cancel. */
export function DeletionBanner() {
  const t = useT();
  const fmt = useFormat();
  const q = useDeletionRequest();
  const cancel = useCancelDeletion();
  const r = q.data;
  if (!r || !(r.state === "SCHEDULED" || r.state === "REQUESTED") || !r.scheduled_for) return null;
  return (
    <div className="flex flex-wrap items-center justify-center gap-3 border-b border-destructive/40 bg-destructive/10 px-4 py-2 text-sm text-glitch-text" role="status">
      <AlertTriangle className="size-4 text-destructive" aria-hidden />
      {t("deletion.scheduledBanner", { date: fmt.date(r.scheduled_for) })}
      <Button size="sm" variant="outline" onClick={() => cancel.mutate()} disabled={cancel.isPending}>
        {t("deletion.cancel")}
      </Button>
    </div>
  );
}
