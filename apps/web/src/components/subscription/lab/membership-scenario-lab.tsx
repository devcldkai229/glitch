"use client";

import { useMemo, useState } from "react";
import Link from "next/link";

import { CommunityHubView } from "@/components/subscription/community-hub-view";
import { CommunityPlansView } from "@/components/subscription/community-plans-view";
import { PersonalExploreView } from "@/components/subscription/personal-explore-view";
import { PersonalHubView } from "@/components/subscription/personal-hub-view";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { communityBySlug } from "@/data/community/fixtures";
import {
  COMMUNITY_DOWNGRADE_ID,
  COMMUNITY_FREE_NEAR_CAP_ID,
  COMMUNITY_PRO_ID,
} from "@/data/subscription/fixtures";
import {
  currentSubscription,
  displayPlanName,
  entitlementFor,
  planForVersion,
} from "@/lib/subscription/selectors";
import { cn } from "@/lib/utils";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

import { evaluateLabInvariants } from "./lab-invariants";
import {
  LAB_GROUP_FILTERS,
  LAB_SCENARIOS,
  runLabScenario,
  type LabScenarioGroup,
  type LabScenarioScript,
} from "./lab-scenarios";

function snapshotLimits(scope: "USER" | "COMMUNITY", subscriberId: string) {
  const state = useSubscriptionPreviewStore.getState();
  if (scope === "USER") {
    const owned = entitlementFor(
      state,
      "USER",
      subscriberId,
      "community.owned_max",
    );
    return {
      plan: displayPlanName(state, "USER", subscriberId),
      ownedMax: owned?.hardLimit ?? 5,
    };
  }
  const members = entitlementFor(
    state,
    "COMMUNITY",
    subscriberId,
    "community.member_limit",
  );
  const channels = entitlementFor(
    state,
    "COMMUNITY",
    subscriberId,
    "community.channel_max",
  );
  return {
    plan: displayPlanName(state, "COMMUNITY", subscriberId),
    members: members?.hardLimit ?? 500,
    channels: channels?.hardLimit ?? 100,
  };
}

export function MembershipScenarioLab() {
  const state = useSubscriptionPreviewStore();
  const setLabSubject = useSubscriptionPreviewStore((s) => s.setLabSubject);
  const setCanManage = useSubscriptionPreviewStore(
    (s) => s.setCanManageCommunityBilling,
  );
  const setUserScenario = useSubscriptionPreviewStore((s) => s.setUserScenario);
  const resetFixture = useSubscriptionPreviewStore((s) => s.resetFixture);
  const advanceClock = useSubscriptionPreviewStore((s) => s.advanceClock);
  const jumpTrialEnd = useSubscriptionPreviewStore((s) => s.jumpTrialEnd);
  const jumpPeriodEnd = useSubscriptionPreviewStore((s) => s.jumpPeriodEnd);
  const jumpGrace = useSubscriptionPreviewStore((s) => s.jumpGrace);
  const changePlan = useSubscriptionPreviewStore((s) => s.changePlan);
  const cancelSubscription = useSubscriptionPreviewStore(
    (s) => s.cancelSubscription,
  );
  const resumeSubscription = useSubscriptionPreviewStore(
    (s) => s.resumeSubscription,
  );
  const failPayment = useSubscriptionPreviewStore((s) => s.failPayment);
  const advance = useSubscriptionPreviewStore((s) => s.advance);
  const reserveQuotaUnits = useSubscriptionPreviewStore(
    (s) => s.reserveQuotaUnits,
  );
  const commitQuotaUnits = useSubscriptionPreviewStore(
    (s) => s.commitQuotaUnits,
  );
  const releaseQuotaUnits = useSubscriptionPreviewStore(
    (s) => s.releaseQuotaUnits,
  );
  const payInvoice = useSubscriptionPreviewStore((s) => s.payInvoice);
  const voidInvoiceById = useSubscriptionPreviewStore((s) => s.voidInvoiceById);
  const clearNotice = useSubscriptionPreviewStore((s) => s.clearNotice);

  const [group, setGroup] = useState<LabScenarioGroup>("All");
  const [active, setActive] = useState<LabScenarioScript | null>(null);
  const [before, setBefore] = useState<ReturnType<typeof snapshotLimits> | null>(
    null,
  );
  const [after, setAfter] = useState<ReturnType<typeof snapshotLimits> | null>(
    null,
  );
  const [copied, setCopied] = useState(false);

  const filtered = useMemo(() => {
    if (group === "All") return LAB_SCENARIOS;
    return LAB_SCENARIOS.filter((s) => s.group === group);
  }, [group]);

  const sub = currentSubscription(
    state,
    state.labScope,
    state.labSubscriberId,
  );
  const plan = sub ? planForVersion(state, sub.planVersionId) : undefined;
  const invariants = useMemo(() => evaluateLabInvariants(state), [state]);

  const previewSlug =
    state.labSubscriberId === COMMUNITY_PRO_ID
      ? "signal-lab"
      : state.labSubscriberId === COMMUNITY_FREE_NEAR_CAP_ID
        ? "pixel-forge"
        : state.labSubscriberId === COMMUNITY_DOWNGRADE_ID
          ? "orbit-ai"
          : "signal-lab";
  const previewCommunity = communityBySlug(previewSlug);
  const previewKind =
    active?.previewKind ??
    (state.labScope === "USER" ? "personal-hub" : "community-hub");

  function runScript(script: LabScenarioScript) {
    const beforeSnap = snapshotLimits(state.labScope, state.labSubscriberId);
    setBefore(beforeSnap);
    runLabScenario(script.id, {
      setUserScenario,
      setCanManageCommunityBilling: setCanManage,
      setLabSubject,
      changePlan,
      cancelSubscription,
      resumeSubscription,
      failPayment,
      advance,
      jumpGrace,
      reserveQuotaUnits,
      commitQuotaUnits,
      releaseQuotaUnits,
      payInvoice,
      voidInvoiceById,
      getState: () => useSubscriptionPreviewStore.getState(),
    });
    const st = useSubscriptionPreviewStore.getState();
    setAfter(snapshotLimits(st.labScope, st.labSubscriberId));
    setActive(script);
  }

  async function copySnapshot() {
    const snap = {
      scenarioClock: state.scenarioClock,
      labScope: state.labScope,
      labSubscriberId: state.labSubscriberId,
      subscription: sub,
      planVersionId: sub?.planVersionId,
      billingEpoch: sub?.billingEpoch,
      labEvents: state.labEvents.slice(-40),
      invariants,
    };
    await navigator.clipboard.writeText(JSON.stringify(snap, null, 2));
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1500);
  }

  return (
    <TooltipProvider delay={200}>
      <div className="flex min-h-0 flex-1 flex-col gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <p className="rounded-md border border-amber-500/25 bg-amber-500/10 px-2 py-1 text-[11px] text-amber-100/90">
            DEMO / NO PAYMENTS
          </p>
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 text-[11px]"
            onClick={() => {
              resetFixture();
              clearNotice();
              setBefore(null);
              setAfter(null);
              setActive(LAB_SCENARIOS[0] ?? null);
            }}
          >
            Reset
          </Button>
          <div className="flex flex-wrap gap-1">
            {LAB_GROUP_FILTERS.map((g) => (
              <button
                key={g}
                type="button"
                onClick={() => setGroup(g)}
                className={cn(
                  "rounded-md px-2 py-1 text-[11px]",
                  group === g
                    ? "bg-white/10 text-glitch-text"
                    : "text-glitch-muted hover:bg-white/5",
                )}
              >
                {g}
              </button>
            ))}
          </div>
        </div>

        <div className="grid min-h-0 flex-1 gap-3 lg:grid-cols-[minmax(240px,280px)_minmax(0,1fr)_minmax(240px,300px)]">
          {/* LEFT: scenarios */}
          <aside className="flex min-h-0 flex-col rounded-xl border border-white/10 bg-glitch-surface/80 p-3">
            <p className="mb-2 text-[11px] text-glitch-muted">Scenario library</p>
            <ul className="min-h-0 flex-1 space-y-1 overflow-y-auto">
              {filtered.map((s) => (
                <li key={s.id}>
                  <button
                    type="button"
                    onClick={() => runScript(s)}
                    className={cn(
                      "w-full rounded-lg border px-2.5 py-2 text-left transition-colors",
                      active?.id === s.id
                        ? "border-amber-400/40 bg-amber-500/10"
                        : "border-transparent hover:bg-white/5",
                    )}
                  >
                    <p className="font-mono text-[10px] text-glitch-muted">
                      {String(s.n).padStart(2, "0")}
                    </p>
                    <p className="text-[13px] font-medium text-glitch-text">
                      {s.title}
                    </p>
                    <p className="mt-0.5 text-[11px] leading-snug text-glitch-muted">
                      {s.blurb}
                    </p>
                  </button>
                </li>
              ))}
            </ul>
          </aside>

          {/* MAIN: always-on preview */}
          <section className="flex min-h-0 flex-col rounded-xl border border-white/10 bg-glitch-bg">
            <div className="flex flex-wrap items-center gap-2 border-b border-white/10 px-3 py-2">
              <p className="text-[12px] text-glitch-muted">
                Live page preview
                {active ? (
                  <span className="text-glitch-text"> · {active.title}</span>
                ) : null}
              </p>
              <Link
                href={active?.previewPath ?? "/app/membership/personal"}
                className={cn(
                  buttonVariants({ variant: "ghost", size: "sm" }),
                  "ml-auto h-7 text-[11px]",
                )}
              >
                Open full page
              </Link>
            </div>
            <div className="min-h-0 flex-1 overflow-auto bg-glitch-bg">
              {previewKind === "personal-explore" ? (
                <div className="p-4 sm:p-6">
                  <PersonalExploreView />
                </div>
              ) : previewKind === "personal-hub" ? (
                <div className="p-4 sm:p-6">
                  <PersonalHubView />
                </div>
              ) : previewKind === "community-plans" && previewCommunity ? (
                <CommunityPlansView community={previewCommunity} />
              ) : previewCommunity ? (
                <CommunityHubView community={previewCommunity} />
              ) : (
                <p className="p-6 text-sm text-glitch-muted">
                  Community fixture missing.
                </p>
              )}
            </div>
          </section>

          {/* RIGHT: what changed */}
          <aside className="flex min-h-0 flex-col gap-3 overflow-y-auto rounded-xl border border-white/10 bg-glitch-surface/80 p-3">
            <div>
              <p className="text-[11px] text-glitch-muted">What changed</p>
              <p className="mt-1 text-[14px] text-glitch-text">
                Current plan:{" "}
                <span className="font-medium">
                  {displayPlanName(
                    state,
                    state.labScope,
                    state.labSubscriberId,
                  )}
                </span>
              </p>
              {before && after ? (
                <ul className="mt-2 space-y-1 text-[12px] text-glitch-muted">
                  <li>
                    Plan: {(before as { plan: string }).plan} →{" "}
                    <span className="text-glitch-text">
                      {(after as { plan: string }).plan}
                    </span>
                  </li>
                  {"ownedMax" in before && "ownedMax" in after ? (
                    <li>
                      Owned limit: {before.ownedMax} →{" "}
                      <span className="text-glitch-text">{after.ownedMax}</span>
                    </li>
                  ) : null}
                  {"members" in before && "members" in after ? (
                    <li>
                      Members: {before.members} →{" "}
                      <span className="text-glitch-text">{after.members}</span>
                    </li>
                  ) : null}
                  {"channels" in before && "channels" in after ? (
                    <li>
                      Channels: {before.channels} →{" "}
                      <span className="text-glitch-text">{after.channels}</span>
                    </li>
                  ) : null}
                  <li className="text-glitch-muted">No actual charge</li>
                </ul>
              ) : (
                <p className="mt-2 text-[12px] text-glitch-muted">
                  Select a scenario to see before / after values.
                </p>
              )}
            </div>

            <div>
              <p className="text-[11px] text-glitch-muted">Friendly timeline</p>
              <ul className="mt-1 max-h-40 space-y-0.5 overflow-y-auto text-[11px]">
                {state.labEvents.length === 0 ? (
                  <li className="text-glitch-muted">No events yet.</li>
                ) : (
                  [...state.labEvents]
                    .reverse()
                    .slice(0, 10)
                    .map((e) => (
                      <li key={e.id} className="text-glitch-muted">
                        <span className="text-glitch-text">{e.kind}</span> —{" "}
                        {e.effect}
                      </li>
                    ))
                )}
              </ul>
            </div>

            <Collapsible defaultOpen={false} className="border-t border-white/10 pt-2">
              <CollapsibleTrigger className="flex w-full items-center justify-between text-left text-[12px] text-glitch-muted hover:text-glitch-text">
                Time travel & events
                <span className="font-mono text-[10px]">▾</span>
              </CollapsibleTrigger>
              <CollapsibleContent className="mt-2 space-y-2">
                <p className="text-[11px] text-glitch-muted">
                  Jump the scenario clock so trials, period ends, and grace
                  windows resolve. Does not call any payment API.
                </p>
                <div className="flex flex-wrap gap-1.5">
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    className="h-7 text-[11px]"
                    onClick={() => advanceClock(1)}
                  >
                    +1 day
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    className="h-7 text-[11px]"
                    onClick={() => advanceClock(7)}
                  >
                    +7 days
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    className="h-7 text-[11px]"
                    onClick={() => jumpTrialEnd(sub?.id)}
                  >
                    Trial end
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    className="h-7 text-[11px]"
                    onClick={() => jumpPeriodEnd(sub?.id)}
                  >
                    Period end
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    className="h-7 text-[11px]"
                    onClick={() => jumpGrace(sub?.id)}
                  >
                    Past grace
                  </Button>
                </div>
                {state.notice ? (
                  <p className="text-[11px] text-amber-100/90" role="status">
                    {state.notice}
                  </p>
                ) : null}
              </CollapsibleContent>
            </Collapsible>

            <Collapsible defaultOpen={false} className="border-t border-white/10 pt-2">
              <CollapsibleTrigger className="flex w-full items-center justify-between text-left text-[12px] text-glitch-muted hover:text-glitch-text">
                Advanced technical inspector
                <span className="font-mono text-[10px]">▾</span>
              </CollapsibleTrigger>
              <CollapsibleContent className="mt-2 space-y-2 text-[10px]">
                <dl className="space-y-1 font-mono text-glitch-muted">
                  <div className="flex justify-between gap-2">
                    <dt>plan_version_id</dt>
                    <dd className="truncate text-glitch-text">
                      {sub?.planVersionId ?? "—"}
                    </dd>
                  </div>
                  <div className="flex justify-between gap-2">
                    <dt>billing_epoch</dt>
                    <dd className="text-glitch-text">
                      {sub?.billingEpoch ?? "—"}
                    </dd>
                  </div>
                  <div className="flex justify-between gap-2">
                    <dt>plan code</dt>
                    <dd className="text-glitch-text">{plan?.code ?? "FREE"}</dd>
                  </div>
                  <div className="flex justify-between gap-2">
                    <dt>internal scenario</dt>
                    <dd className="truncate text-glitch-text">
                      {active?.technicalTitle ?? "—"}
                    </dd>
                  </div>
                </dl>
                <div className="flex flex-wrap gap-1">
                  {invariants.map((inv) => (
                    <Tooltip key={inv.id}>
                      <TooltipTrigger
                        render={
                          <span
                            className={cn(
                              "cursor-default rounded px-1.5 py-0.5 text-[9px] font-medium",
                              inv.pass
                                ? "bg-emerald-500/15 text-emerald-200"
                                : "bg-red-500/15 text-red-200",
                            )}
                          />
                        }
                      >
                        {inv.pass ? "PASS" : "FAIL"} · {inv.label}
                      </TooltipTrigger>
                      <TooltipContent>{inv.detail}</TooltipContent>
                    </Tooltip>
                  ))}
                </div>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  className="h-7 text-[11px]"
                  onClick={() => void copySnapshot()}
                >
                  {copied ? "Copied" : "Copy JSON"}
                </Button>
              </CollapsibleContent>
            </Collapsible>
          </aside>
        </div>
      </div>
    </TooltipProvider>
  );
}
