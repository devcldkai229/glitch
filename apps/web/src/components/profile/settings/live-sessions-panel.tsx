"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Laptop, LogOut, Smartphone } from "lucide-react";
import { toast } from "sonner";

import { EmptyState, ErrorState, ListSkeleton } from "@/components/common/states";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useFormat, useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";

type SessionWire = {
  id: string;
  device_label?: string;
  started_at: string;
  last_active_at?: string;
  session_status: "active" | "revoked";
  current_session: boolean;
};

const KEY = ["identity", "sessions"] as const;

/** Signed-in devices of the account, with sign-out per device or everywhere else. */
export function LiveSessionsPanel() {
  const t = useT();
  const fmt = useFormat();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: KEY,
    queryFn: () => bffFetch<{ items: SessionWire[] }>("/api/gw/identity/me/sessions?limit=50"),
  });
  const revoke = useMutation({
    mutationFn: (id: string) => bffFetch(`/api/gw/identity/me/sessions/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      toast.success(t("sessions.signedOut"));
      void qc.invalidateQueries({ queryKey: KEY });
    },
    onError: () => toast.error(t("sessions.failed")),
  });
  const others = useMutation({
    mutationFn: () => bffFetch<{ revoked: number }>("/api/gw/identity/me/sessions/revoke-others", { method: "POST", body: {} }),
    onSuccess: (r) => {
      toast.success(t("sessions.signedOutOthers", { count: r.revoked }));
      void qc.invalidateQueries({ queryKey: KEY });
    },
    onError: () => toast.error(t("sessions.failed")),
  });

  const active = (q.data?.items ?? []).filter((s) => s.session_status === "active");
  const hasOthers = active.some((s) => !s.current_session);

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <p className="max-w-xl text-sm text-glitch-muted">{t("sessions.subtitle")}</p>
        {hasOthers ? (
          <Button variant="outline" onClick={() => others.mutate()} disabled={others.isPending}>
            <LogOut aria-hidden /> {t("sessions.signOutOthers")}
          </Button>
        ) : null}
      </div>

      {q.isPending ? (
        <ListSkeleton rows={3} />
      ) : q.isError ? (
        <ErrorState onRetry={() => void q.refetch()} />
      ) : active.length === 0 ? (
        <EmptyState icon={Laptop} title={t("sessions.empty")} />
      ) : (
        <ul className="divide-y divide-glitch-border/60 rounded-xl border border-glitch-border">
          {active.map((s) => {
            const label = s.device_label ?? t("sessions.unknownDevice");
            const Icon = /iOS|Android/.test(label) ? Smartphone : Laptop;
            return (
              <li key={s.id} className="flex flex-wrap items-center gap-3 px-4 py-3">
                <Icon className="size-5 text-glitch-muted" aria-hidden />
                <div className="min-w-0 flex-1">
                  <p className="flex items-center gap-2 text-sm font-medium text-glitch-text">
                    {label}
                    {s.current_session ? <Badge variant="secondary">{t("sessions.current")}</Badge> : null}
                  </p>
                  <p className="text-xs text-glitch-muted">
                    {s.last_active_at
                      ? t("sessions.lastActive", { when: fmt.relative(s.last_active_at) })
                      : t("sessions.started", { when: fmt.relative(s.started_at) })}
                  </p>
                </div>
                {!s.current_session ? (
                  <Button size="sm" variant="ghost" onClick={() => revoke.mutate(s.id)} disabled={revoke.isPending}>
                    {t("sessions.signOut")}
                  </Button>
                ) : null}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
