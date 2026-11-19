"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, CreditCard, Gauge, Minus, ReceiptText, Sparkles, Star } from "lucide-react";
import { toast } from "sonner";

import { UsageMeter } from "@/components/common/layout";
import { CardsSkeleton, EmptyState, ErrorState } from "@/components/common/states";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useShell } from "@/hooks/bff/use-shell";
import { newIdempotencyKey } from "@/hooks/use-community-access-token";
import { bffFetch, BffError } from "@/lib/bff/client";
import { bffKeys } from "@/lib/bff/query-keys";
import {
  featureLabel,
  featureLine,
  money,
  planAction,
  statusView,
  type BillingWire,
  type PlanWire,
  type StatusView,
} from "@/lib/subscription/live";
import { cn } from "@/lib/utils";

const TONE: Record<StatusView["tone"], string> = {
  success: "bg-glitch-success/15 text-glitch-success",
  info: "bg-glitch-accent/15 text-glitch-accent",
  warning: "bg-glitch-warning/15 text-glitch-warning",
  danger: "bg-glitch-danger/15 text-glitch-danger",
  muted: "bg-glitch-surface-2 text-glitch-muted",
};

const INVOICE_TONE: Record<string, string> = {
  PAID: "bg-glitch-success/15 text-glitch-success",
  ISSUED: "bg-glitch-warning/15 text-glitch-warning",
  VOID: "bg-glitch-surface-2 text-glitch-muted",
  DRAFT: "bg-glitch-surface-2 text-glitch-muted",
};

const date = (iso: string | null) => (iso ? new Date(iso).toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" }) : "—");

function errorText(err: unknown): string {
  if (!(err instanceof BffError)) return "Something went wrong.";
  switch (err.code) {
    case "ALREADY_SUBSCRIBED":
      return "You already have a subscription.";
    case "VERSION_CONFLICT":
      return "Your plan changed in another tab — refreshed.";
    case "CONFLICT":
      return "That isn't possible right now (pay the open invoice first?).";
    case "FORBIDDEN":
      return "Only the community owner can change its plan.";
    default:
      return err.message;
  }
}

/**
 * Plans & billing for a user or a community: current plan with a plain
 * status sentence, plan cards with clear actions, usage meters and invoices.
 * One BFF request loads everything; actions refresh it.
 */
export function LiveBillingView({ scope, communityId, title }: { scope: "USER" | "COMMUNITY"; communityId?: string; title?: string }) {
  const qc = useQueryClient();
  const meId = useShell().data?.me?.id;
  const key = bffKeys.billing(scope, communityId);
  const q = useQuery({
    queryKey: key,
    queryFn: ({ signal }) =>
      bffFetch<BillingWire>(`/api/bff/billing?scope=${scope}${communityId ? `&id=${communityId}` : ""}`, { signal }),
    staleTime: 60_000,
  });
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: key });
    void qc.invalidateQueries({ queryKey: bffKeys.shell });
  };
  const sub = q.data?.overview.subscription ?? null;
  const act = useMutation({
    mutationFn: async (v: { kind: "subscribe" | "change" | "cancel" | "resume"; plan?: PlanWire }) => {
      const gw = "/api/gw/subscription/v1";
      if (v.kind === "subscribe") {
        return bffFetch(`${gw}/subscriptions`, {
          method: "POST",
          headers: { "Idempotency-Key": newIdempotencyKey() },
          body: { subscriber_type: scope, subscriber_id: scope === "COMMUNITY" ? communityId : meId, plan_code: v.plan!.code },
        });
      }
      const ifMatch = { "If-Match": `"${sub!.version}"` };
      if (v.kind === "change") return bffFetch(`${gw}/subscriptions/${sub!.id}/change-plan`, { method: "POST", headers: ifMatch, body: { plan_code: v.plan!.code } });
      if (v.kind === "cancel") return bffFetch(`${gw}/subscriptions/${sub!.id}/cancel`, { method: "POST", headers: ifMatch, body: { at_period_end: true } });
      return bffFetch(`${gw}/subscriptions/${sub!.id}/resume`, { method: "POST", headers: ifMatch });
    },
    onSuccess: (_d, v) => {
      toast.success(
        v.kind === "subscribe" ? `Welcome to ${v.plan!.name}!` : v.kind === "change" ? "Plan updated." : v.kind === "cancel" ? "Your plan will end at the period end." : "Your plan will continue.",
      );
      refresh();
    },
    onError: (err) => {
      toast.error(errorText(err));
      refresh();
    },
  });

  if (q.isPending) {
    return (
      <div className="space-y-6">
        <CardsSkeleton count={1} />
        <CardsSkeleton count={3} />
      </div>
    );
  }
  if (q.isError) return <ErrorState title="Billing is unavailable" description={errorText(q.error)} onRetry={() => void q.refetch()} />;

  const data = q.data;
  const current = sub?.plan ?? data.overview.plan;
  const status = statusView(sub);
  const plans = [...(data.plans?.items ?? [])].sort((a, b) => a.tier_rank - b.tier_rank);
  const usage = data.overview.usage ?? [];
  const invoices = data.invoices?.items ?? [];

  return (
    <div className="space-y-8">
      {/* Current plan */}
      <section className="relative overflow-hidden rounded-3xl border border-glitch-border/70 bg-gradient-to-br from-glitch-accent/15 via-glitch-surface to-glitch-surface p-6 sm:p-8">
        <div aria-hidden className="pointer-events-none absolute -top-16 -right-16 size-56 rounded-full bg-glitch-accent/20 blur-3xl" />
        <div className="relative flex flex-wrap items-start justify-between gap-6">
          <div className="space-y-3">
            <p className="text-xs font-semibold tracking-wider text-glitch-muted uppercase">{title ?? (scope === "USER" ? "Your plan" : "Community plan")}</p>
            <div className="flex flex-wrap items-center gap-3">
              <h2 className="font-display text-3xl font-semibold text-glitch-text">{current.name}</h2>
              <span className={cn("rounded-full px-2.5 py-0.5 text-xs font-semibold", TONE[status.tone])}>{status.label}</span>
            </div>
            <p className="text-sm text-glitch-muted">
              {money(current.price_minor, current.currency)}
              {current.price_minor > 0 ? ` / ${current.billing_period === "YEARLY" ? "year" : "month"}` : ""}
            </p>
            {status.detail ? <p className="max-w-lg text-sm text-glitch-text/90">{status.detail}</p> : null}
          </div>
          {sub && ["TRIALING", "ACTIVE"].includes(sub.status) ? (
            <div className="flex gap-2">
              {sub.cancel_at_period_end ? (
                <Button onClick={() => act.mutate({ kind: "resume" })} disabled={act.isPending}>
                  <Sparkles /> Keep my plan
                </Button>
              ) : (
                <Button variant="outline" onClick={() => act.mutate({ kind: "cancel" })} disabled={act.isPending}>
                  Cancel plan
                </Button>
              )}
            </div>
          ) : null}
        </div>
      </section>

      {/* Plans */}
      <section aria-labelledby="plans-h" className="space-y-4">
        <h3 id="plans-h" className="flex items-center gap-2 font-display text-lg font-semibold text-glitch-text">
          <Star className="size-4 text-glitch-accent" aria-hidden /> Plans
        </h3>
        {plans.length === 0 ? (
          <EmptyState compact icon={Star} title="No plans available" />
        ) : (
          <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
            {plans.map((p) => {
              const action = planAction(p, sub);
              const featured = action === "upgrade" || (action === "subscribe" && p.tier_rank === plans[plans.length - 1].tier_rank);
              return (
                <article
                  key={p.code}
                  className={cn(
                    "flex flex-col rounded-2xl border bg-glitch-surface p-5 transition-shadow",
                    action === "current" ? "border-glitch-accent ring-1 ring-glitch-accent/40" : "border-glitch-border/70 hover:shadow-lg",
                  )}
                >
                  <div className="flex items-center justify-between gap-2">
                    <h4 className="font-display text-lg font-semibold text-glitch-text">{p.name}</h4>
                    {action === "current" ? <Badge>Current</Badge> : featured ? <Badge variant="secondary">Popular</Badge> : null}
                  </div>
                  <p className="mt-2">
                    <span className="font-display text-3xl font-semibold text-glitch-text">{p.price_minor === 0 ? "$0" : money(p.price_minor, p.currency)}</span>
                    {p.price_minor > 0 ? <span className="text-sm text-glitch-muted"> / {p.billing_period === "YEARLY" ? "year" : "month"}</span> : null}
                  </p>
                  {p.trial_days ? <p className="mt-1 text-xs font-medium text-glitch-success">{p.trial_days}-day free trial</p> : <p className="mt-1 text-xs text-transparent">.</p>}
                  <ul className="mt-4 flex-1 space-y-2 text-sm">
                    {p.entitlements.map((e) => {
                      const f = featureLine(e);
                      return (
                        <li key={e.feature} className={cn("flex items-start gap-2", f.included ? "text-glitch-text" : "text-glitch-muted line-through decoration-glitch-muted/40")}>
                          {f.included ? <Check className="mt-0.5 size-4 shrink-0 text-glitch-success" aria-hidden /> : <Minus className="mt-0.5 size-4 shrink-0" aria-hidden />}
                          {f.text}
                        </li>
                      );
                    })}
                  </ul>
                  <div className="mt-5">
                    {action === "current" ? (
                      <Button className="w-full" variant="secondary" disabled>
                        Your current plan
                      </Button>
                    ) : action === "scheduled" ? (
                      <Button className="w-full" variant="secondary" disabled>
                        Starts next period
                      </Button>
                    ) : action === "none" ? (
                      <Button className="w-full" variant="ghost" disabled>
                        Cancel your plan to return here
                      </Button>
                    ) : (
                      <Button
                        className="w-full"
                        variant={action === "downgrade" ? "outline" : "default"}
                        disabled={act.isPending}
                        onClick={() => act.mutate({ kind: action === "subscribe" ? "subscribe" : "change", plan: p })}
                      >
                        {action === "subscribe" ? (p.trial_days ? "Start free trial" : `Choose ${p.name}`) : action === "upgrade" ? `Upgrade to ${p.name}` : `Switch to ${p.name}`}
                      </Button>
                    )}
                    {action === "downgrade" ? <p className="mt-2 text-center text-xs text-glitch-muted">Takes effect at the end of this period.</p> : null}
                  </div>
                </article>
              );
            })}
          </div>
        )}
      </section>

      {/* Usage */}
      <section aria-labelledby="usage-h" className="space-y-4">
        <h3 id="usage-h" className="flex items-center gap-2 font-display text-lg font-semibold text-glitch-text">
          <Gauge className="size-4 text-glitch-accent" aria-hidden /> Usage this period
        </h3>
        <div className="rounded-2xl border border-glitch-border/70 bg-glitch-surface p-5">
          {usage.length === 0 ? (
            <EmptyState compact icon={Gauge} title="Nothing used yet" description="Metered features show up here once you use them." />
          ) : (
            <div className="grid gap-5 md:grid-cols-2">
              {usage.map((u) => (
                <UsageMeter key={u.feature} label={featureLabel(u.feature)} used={u.consumed + u.reserved} limit={u.limit} />
              ))}
            </div>
          )}
        </div>
      </section>

      {/* Invoices */}
      <section aria-labelledby="inv-h" className="space-y-4">
        <h3 id="inv-h" className="flex items-center gap-2 font-display text-lg font-semibold text-glitch-text">
          <ReceiptText className="size-4 text-glitch-accent" aria-hidden /> Invoices
        </h3>
        <div className="overflow-hidden rounded-2xl border border-glitch-border/70 bg-glitch-surface">
          {invoices.length === 0 ? (
            <EmptyState compact icon={CreditCard} title="No invoices yet" description="Invoices appear when a paid plan bills." />
          ) : (
            <table className="w-full text-sm">
              <thead className="bg-glitch-surface-2/60 text-left text-xs text-glitch-muted">
                <tr>
                  <th className="px-5 py-2.5 font-medium">Invoice</th>
                  <th className="px-5 py-2.5 font-medium max-sm:hidden">Period</th>
                  <th className="px-5 py-2.5 font-medium">Amount</th>
                  <th className="px-5 py-2.5 font-medium">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-glitch-border/50">
                {invoices.map((i) => (
                  <tr key={i.id} className="hover:bg-glitch-surface-2/40">
                    <td className="px-5 py-3 font-mono text-xs text-glitch-text">{i.number}</td>
                    <td className="px-5 py-3 text-glitch-muted max-sm:hidden">
                      {date(i.period_start)} – {date(i.period_end)}
                    </td>
                    <td className="px-5 py-3 tabular-nums text-glitch-text">{money(i.total_minor, i.currency)}</td>
                    <td className="px-5 py-3">
                      <span className={cn("rounded-full px-2 py-0.5 text-xs font-semibold", INVOICE_TONE[i.status] ?? INVOICE_TONE.DRAFT)}>
                        {i.status === "ISSUED" ? "Due" : i.status === "PAID" ? "Paid" : i.status === "VOID" ? "Void" : "Draft"}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </section>
    </div>
  );
}
