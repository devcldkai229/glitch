/**
 * Every named operator action: which service runs it, with which body, and
 * (for a T3 action) the exact target and parameters an approval binds
 * (contracts/ops/*.md). The tier comes from the operator's own permissions,
 * so the page never decides how dangerous something is.
 */
export type Vars = Record<string, unknown>;

export type Field = {
  name: string;
  type: "text" | "email" | "textarea" | "number" | "select" | "roles" | "datetime";
  options?: readonly string[];
  optional?: boolean;
};

export type Spec = {
  perm: string;
  service: string;
  method?: "POST" | "DELETE";
  path: (v: Vars) => string;
  body?: (v: Vars) => unknown;
  fields?: Field[];
  /** T3 only. */
  target?: (v: Vars) => string;
  params?: (v: Vars) => Vars;
  danger?: boolean;
  /** The action that undoes this one, with the same vars. */
  undo?: string;
  /** Suggested reason code. */
  reason?: string;
  ifMatch?: boolean;
};

export const ROLES = ["SUPPORT", "TRUST_SAFETY", "BILLING_OPS", "COMMERCE_OPS", "AI_OPS", "PLATFORM_OPS", "SECURITY_AUDITOR", "PLATFORM_ADMIN"] as const;
export const AI_FEATURES = ["search", "qa", "catchup", "interpreter", "voice_memory", "lens"] as const;
export const AUDIT_SERVICES = ["identity", "community", "messaging", "broadcast", "media", "publishing", "commerce", "cosmetics", "payment", "subscription"] as const;
export const CASE_KINDS = ["ACCOUNT", "PAYMENT", "SAFETY", "CONTENT", "COMMERCE", "AI", "PLATFORM", "OTHER"] as const;
export const CASE_STATUSES = ["OPEN", "IN_PROGRESS", "WAITING", "RESOLVED", "CLOSED"] as const;
export const PRIORITIES = ["P1", "P2", "P3", "P4"] as const;

const sorted = (v: unknown) => [...new Set((v as string[] | undefined) ?? [])].sort();
const text = (v: unknown) => String(v ?? "").trim();
const iso = (v: unknown) => (v ? new Date(String(v)).toISOString().replace(/\.\d+Z$/, "Z") : null);

const simple = (perm: string, service: string, path: (v: Vars) => string, more: Partial<Spec> = {}): Spec => ({ perm, service, path, ...more });
const user = (perm: string, op: string, more: Partial<Spec> = {}) => simple(perm, "identity", (v) => `users/${v.id}/${op}`, more);
const community = (perm: string, op: string, more: Partial<Spec> = {}) => simple(perm, "community", (v) => `communities/${v.id}/${op}`, more);
const replay = (service: string) =>
  simple(`${service}.deadletter.replay`, service, () => "dead-letters/replay", { body: (v) => ({ event_ids: v.event_ids }), reason: "INCIDENT" });
const aiScope = (perm: string, feature: string) =>
  simple(perm, "identity", () => `ai/scopes/${feature}`, {
    body: (v) => ({ value: v.value, scope_type: v.scope_type, scope_id: text(v.scope_id) }),
    fields: [{ name: "scope_type", type: "select", options: ["community", "channel"] }, { name: "scope_id", type: "text" }],
  });
const value = (v: Vars) => ({ value: v.value });

const staffParams = {
  invite: (v: Vars) => ({ email: text(v.email).toLowerCase(), display_name: text(v.display_name), roles: sorted(v.roles) }),
  roles: (v: Vars) => ({ staff_id: v.id, grant: sorted(v.grant), revoke: sorted(v.revoke), expires_at: iso(v.expires_at) }),
};

export const ACTIONS: Record<string, Spec> = {
  // Users
  "user.suspend": user("identity.user.suspend", "suspend", { danger: true, undo: "user.unsuspend", ifMatch: true, reason: "POLICY_VIOLATION" }),
  "user.unsuspend": user("identity.user.unsuspend", "unsuspend", { undo: "user.suspend", ifMatch: true }),
  "user.revoke": user("identity.user.sessions_revoke", "sessions/revoke"),
  "user.reveal": user("identity.user.pii_reveal", "pii/reveal", { body: () => ({ fields: ["email"] }), reason: "USER_REQUEST" }),
  "user.disable": user("identity.user.disable", "disable", { danger: true, target: (v) => `user:${v.id}`, params: (v) => ({ user_id: v.id }) }),

  // Communities
  "community.takedown": community("community.community.takedown", "takedown", { danger: true, undo: "community.restore", reason: "POLICY_VIOLATION" }),
  "community.restore": community("community.community.restore", "restore"),
  "community.ai_disable": community("community.community.ai_disable", "ai-disable", { undo: "community.ai_enable" }),
  "community.ai_enable": community("community.community.ai_disable", "ai-enable", { undo: "community.ai_disable" }),
  "community.delist": community("community.discovery.delist", "delist", { undo: "community.relist" }),
  "community.relist": community("community.discovery.delist", "relist", { undo: "community.delist" }),

  // Content
  "report.dismiss": simple("messaging.report.resolve", "messaging", (v) => `reports/${v.id}/resolve`, { body: () => ({ state: "DISMISSED" }), reason: "SECURITY_REVIEW" }),
  "report.resolve": simple("messaging.report.resolve", "messaging", (v) => `reports/${v.id}/resolve`, { body: () => ({ state: "ACTIONED" }), reason: "POLICY_VIOLATION" }),
  "message.remove": simple("messaging.message.remove", "messaging", (v) => `messages/${v.id}/remove`, { danger: true, reason: "POLICY_VIOLATION" }),
  "live.terminate": simple("broadcast.live.terminate", "broadcast", (v) => `broadcasts/${v.id}/terminate`, { danger: true, reason: "POLICY_VIOLATION" }),
  "voice.disconnect": simple("media.voice.disconnect", "media", (v) => `voice-channels/${v.id}/disconnect`, { body: (v) => (v.user_ids ? { user_ids: v.user_ids } : {}), danger: true }),
  "glint.takedown": simple("publishing.glint.takedown", "publishing", (v) => `glints/${v.id}/takedown`, { danger: true, reason: "POLICY_VIOLATION" }),

  // Payments and billing
  "refund.retry": simple("payment.refund.retry", "payment", (v) => `refunds/${v.id}/retry`, { reason: "PROVIDER_FAILURE" }),
  "refund.create": simple("payment.refund.create", "payment", (v) => `intents/${v.id}/refunds`, {
    danger: true,
    fields: [{ name: "refund_reason", type: "select", options: ["OPERATOR", "DUPLICATE_PAYMENT", "LATE_PAYMENT"] }],
    body: (v) => ({ reason: v.refund_reason }),
    target: (v) => `intent:${v.id}`,
    params: (v) => ({ intent_id: v.id, reason: v.refund_reason }),
  }),
  "refund.settle": simple("payment.refund.manual_settle", "payment", (v) => `refunds/${v.id}/manual-settle`, {
    danger: true,
    fields: [{ name: "bank_reference", type: "text" }],
    body: (v) => ({ bank_reference: text(v.bank_reference) }),
    target: (v) => `refund:${v.id}`,
    params: (v) => ({ refund_id: v.id, bank_reference: text(v.bank_reference) }),
  }),
  "payment.replay": replay("payment"),
  "commerce.replay": replay("commerce"),
  "plan.override": simple("subscription.override.grant", "subscription", (v) => `subscribers/${v.id}/override`, {
    fields: [{ name: "plan_code", type: "text" }, { name: "days", type: "number" }],
    body: (v) => ({ subscriber_type: v.subscriber_type, plan_code: text(v.plan_code), days: Number(v.days) }),
    target: (v) => `subscriber:${v.id}`,
    params: (v) => ({ subscriber_id: v.id, subscriber_type: v.subscriber_type, plan_code: text(v.plan_code), days: Number(v.days) }),
  }),

  // Commerce and cosmetics
  "gift.refund": simple("commerce.gift.refund", "commerce", (v) => `gift-sends/${v.id}/refund`, {
    danger: true,
    target: (v) => `gift_send:${v.id}`,
    params: (v) => ({ gift_send_id: v.id }),
  }),
  "item.retire": simple("cosmetics.item.retire", "cosmetics", (v) => `items/${v.id}/retire`, { danger: true }),
  "designer.grant": simple("cosmetics.designer.grant", "cosmetics", (v) => `designers/${text(v.user_id)}/grant`, { fields: [{ name: "user_id", type: "text" }], reason: "ACCESS_CHANGE" }),
  "designer.revoke": simple("cosmetics.designer.grant", "cosmetics", (v) => `designers/${v.user_id}/revoke`, { danger: true, reason: "ACCESS_CHANGE" }),

  // AI
  "ai.stop_all": simple("ai.emergency.stop", "identity", () => "ai/stop-all", { body: value, danger: true, reason: "INCIDENT" }),
  "ai.start_all": simple("ai.emergency.stop", "identity", () => "ai/stop-all", { body: value, reason: "INCIDENT" }),
  "ai.stop": simple("ai.emergency.stop", "identity", (v) => `ai/stop/${v.name}`, { body: value, danger: true, reason: "INCIDENT" }),
  "ai.start": simple("ai.emergency.stop", "identity", (v) => `ai/stop/${v.name}`, { body: value, reason: "INCIDENT" }),
  "ai.provider": simple("ai.provider.toggle", "identity", (v) => `ai/providers/${v.name}`, { body: value, reason: "PROVIDER_FAILURE" }),
  "ai.budget": simple("ai.budget.adjust", "identity", () => "ai/budgets", {
    fields: [{ name: "scope_id", type: "text", optional: true }, { name: "tokens", type: "number" }],
    body: (v) => ({ value: Number(v.tokens), ...(text(v.scope_id) ? { scope_type: "community", scope_id: text(v.scope_id) } : {}) }),
  }),
  "ai.override_remove": simple("ai.budget.adjust", "identity", () => "ai/budgets", {
    body: (v) => ({ value: null, ...(v.scope_type && v.scope_type !== "global" ? { scope_type: v.scope_type, scope_id: v.scope_id } : {}) }),
  }),
  "ai.scope.lens": aiScope("ai.lens.disable", "lens"),
  "ai.scope.interpreter": aiScope("ai.interpreter.disable", "interpreter"),
  "ai.scope.voice_memory": aiScope("ai.voicememory.disable", "voice_memory"),
  "ai.policy": simple("ai.policy.edit", "identity", (v) => `ai/policies/${v.key}`, {
    fields: [{ name: "value", type: "select", options: ["configured", "local_first", "local_only"] }],
    body: value,
    target: (v) => `ai_policy:${v.key}`,
    params: (v) => ({ key: v.key, value: v.value }),
  }),

  // Platform
  "config.set": simple("platform.config.edit", "identity", (v) => `config/${v.key}`, {
    danger: true,
    body: value,
    target: (v) => `config:${v.key}`,
    params: (v) => ({ key: v.key, value: v.value }),
  }),
  "audit.export": simple("audit.log.export", "identity", () => "audit/export", {
    fields: [{ name: "service", type: "select", options: AUDIT_SERVICES }, { name: "from", type: "datetime" }, { name: "to", type: "datetime" }],
    body: (v) => ({ service: v.service, from: iso(v.from), to: iso(v.to) }),
    target: (v) => `audit:${v.service}`,
    params: (v) => ({ service: v.service, from: iso(v.from), to: iso(v.to) }),
    reason: "SECURITY_REVIEW",
  }),

  // Staff
  "staff.invite": simple("identity.staff.manage", "identity", () => "staff/invite", {
    fields: [{ name: "email", type: "email" }, { name: "display_name", type: "text" }, { name: "roles", type: "roles" }],
    body: staffParams.invite,
    target: () => "staff:new",
    params: staffParams.invite,
    reason: "ACCESS_CHANGE",
  }),
  "staff.roles": simple("identity.role.assign", "identity", (v) => `staff/${v.id}/roles`, {
    fields: [{ name: "grant", type: "roles", optional: true }, { name: "revoke", type: "roles", optional: true }, { name: "expires_at", type: "datetime", optional: true }],
    body: (v) => {
      const p = staffParams.roles(v);
      return { grant: p.grant, revoke: p.revoke, expires_at: p.expires_at };
    },
    target: (v) => `staff:${v.id}`,
    params: staffParams.roles,
    reason: "ACCESS_CHANGE",
  }),
  "staff.status": simple("identity.staff.manage", "identity", (v) => `staff/${v.id}/status`, {
    danger: true,
    fields: [{ name: "status", type: "select", options: ["SUSPENDED", "ACTIVE", "DISABLED"] }],
    body: (v) => ({ status: v.status }),
    target: (v) => `staff:${v.id}`,
    params: (v) => ({ staff_id: v.id, status: v.status }),
    reason: "ACCESS_CHANGE",
  }),
  "staff.mfa": simple("identity.staff.mfa_reset", "identity", (v) => `staff/${v.id}/mfa/reset`, {
    danger: true,
    target: (v) => `staff:${v.id}`,
    params: (v) => ({ staff_id: v.id }),
    reason: "ACCESS_CHANGE",
  }),
  "staff.sessions": simple("identity.staff.sessions_revoke", "identity", (v) => `staff/${v.id}/sessions${v.sid ? `/${v.sid}` : ""}`, { method: "DELETE", danger: true, reason: "ACCESS_CHANGE" }),

  // Cases
  "case.new": simple("case.case.manage", "identity", () => "cases", {
    fields: [
      { name: "subject", type: "text" },
      { name: "kind", type: "select", options: CASE_KINDS },
      { name: "priority", type: "select", options: ["P3", "P1", "P2", "P4"] },
      { name: "target_type", type: "text", optional: true },
      { name: "target_id", type: "text", optional: true },
      { name: "case_note", type: "textarea", optional: true },
    ],
    body: (v) => ({ subject: text(v.subject), kind: v.kind, priority: v.priority, target_type: text(v.target_type) || null, target_id: text(v.target_id) || null, note: text(v.case_note) }),
    reason: "USER_REQUEST",
  }),
  "case.update": simple("case.case.manage", "identity", (v) => `cases/${v.id}`, {
    fields: [
      { name: "status", type: "select", options: CASE_STATUSES },
      { name: "priority", type: "select", options: PRIORITIES },
      { name: "case_note", type: "textarea", optional: true },
    ],
    body: (v) => ({ status: v.status, priority: v.priority, note: text(v.case_note) }),
    reason: "USER_REQUEST",
  }),
  "case.take": simple("case.case.assign", "identity", (v) => `cases/${v.id}/assign`, { body: () => ({ assignee_id: "me" }), reason: "USER_REQUEST", undo: "case.release" }),
  "case.release": simple("case.case.assign", "identity", (v) => `cases/${v.id}/assign`, { body: () => ({ assignee_id: null }), reason: "USER_REQUEST" }),
};

/** An approval as Identity returns it. */
export type Approval = {
  id: string;
  action: string;
  target_ref: string;
  params_summary: Vars;
  status: string;
  requester_id: string;
  approver_id: string | null;
  reason_code: string;
  reason_note: string | null;
  case_id: string | null;
  decision_note: string | null;
  created_at: string;
  expires_at: string;
  version: number;
};

/** The action an approval allows, and the variables that rebuild its exact request. */
export function actionOf(a: Pick<Approval, "action" | "target_ref" | "params_summary">): { name: string; spec: Spec; vars: Vars } | null {
  const name =
    a.action === "identity.staff.manage"
      ? a.target_ref === "staff:new" ? "staff.invite" : "staff.status"
      : Object.keys(ACTIONS).find((k) => ACTIONS[k].perm === a.action && ACTIONS[k].params);
  if (!name) return null;
  const id = a.target_ref.slice(a.target_ref.indexOf(":") + 1);
  const p = a.params_summary ?? {};
  return { name, spec: ACTIONS[name], vars: { ...p, id, ...(name === "refund.create" ? { refund_reason: p.reason } : {}) } };
}

/** Which permission approves an action (contracts/ops/permissions.yaml, approved_by). */
export const APPROVER: Record<string, string> = {
  "identity.user.disable": "identity.user.approve_disable",
  "identity.staff.manage": "governance.access.approve",
  "identity.staff.mfa_reset": "governance.access.approve",
  "identity.role.assign": "governance.access.approve",
  "commerce.gift.refund": "commerce.gift.approve_refund",
  "payment.refund.create": "payment.refund.approve",
  "payment.refund.manual_settle": "payment.refund.approve",
  "subscription.override.grant": "subscription.override.approve",
  "ai.policy.edit": "ai.policy.approve",
  "platform.config.edit": "platform.config.approve",
  "audit.log.export": "audit.log.approve_export",
};
