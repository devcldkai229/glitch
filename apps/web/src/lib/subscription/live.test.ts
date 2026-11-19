// Run: cd apps/web && node --test --experimental-strip-types src/lib/subscription/live.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { featureLine, planAction, statusView, usagePercent, type PlanWire, type SubscriptionWire } from "./live.ts";

const plan = (code: string, rank: number, price: number): PlanWire => ({
  code, name: code, scope: "USER", tier_rank: rank, billing_period: "MONTHLY", price_minor: price, currency: "USD", trial_days: null, entitlements: [],
});
const sub = (p: PlanWire, extra: Partial<SubscriptionWire> = {}): SubscriptionWire => ({
  id: "s", status: "ACTIVE", plan: p, current_period_end: "2026-12-19T00:00:00Z", trial_end: null, grace_until: null,
  cancel_at_period_end: false, version: 3, scheduled_plan: null, open_invoice: null, ...extra,
});

test("plan actions", () => {
  const free = plan("FREE", 0, 0), plus = plan("PLUS", 10, 999), pro = plan("PRO", 20, 1999);
  assert.equal(planAction(free, null), "current");
  assert.equal(planAction(plus, null), "subscribe");
  assert.equal(planAction(plus, sub(plus)), "current");
  assert.equal(planAction(pro, sub(plus)), "upgrade");
  assert.equal(planAction(plus, sub(pro)), "downgrade");
  assert.equal(planAction(plus, sub(pro, { scheduled_plan: plus })), "scheduled");
  assert.equal(planAction(free, sub(plus)), "none");
  assert.equal(planAction(plus, sub(plus, { status: "CANCELED" })), "subscribe");
});

test("status copy", () => {
  const p = plan("PLUS", 10, 999);
  assert.equal(statusView(null).label, "Free");
  assert.equal(statusView(sub(p, { cancel_at_period_end: true })).label, "Ending");
  assert.equal(statusView(sub(p, { status: "PAST_DUE" })).tone, "danger");
  assert.match(statusView(sub(p, { open_invoice: { id: "i", number: "INV-1", status: "ISSUED", period_start: "", period_end: "", total_minor: 1, currency: "USD", issued_at: null, due_at: null, paid_at: null } })).detail ?? "", /Benefits start/);
});

test("features and usage", () => {
  assert.deepEqual(featureLine({ feature: "community.member_limit", enabled: true, limit: null, period: null }), { text: "Unlimited members", included: true });
  assert.equal(featureLine({ feature: "ai.tokens_month", enabled: false, limit: 0, period: "MONTH" }).included, false);
  assert.equal(usagePercent({ feature: "x", consumed: 40, reserved: 10, limit: 100, period_end: "" }), 50);
  assert.equal(usagePercent({ feature: "x", consumed: 40, reserved: 10, limit: null, period_end: "" }), 0);
});
