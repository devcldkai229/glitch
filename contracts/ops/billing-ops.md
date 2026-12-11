# Billing ops API (Subscription)

GL-ADR-068 (**Proposed**). Status: **IMPLEMENTED** (2026-12-11). Service `services/subscription`. Payments and refunds: [payment-ops.md](payment-ops.md).

| Route | Permission (tier) | Answer |
|---|---|---|
| `GET /ops/v1/plans` | `subscription.billing.read` (T0) | The plan catalogue |
| `GET /ops/v1/billing/{USER\|COMMUNITY}/{id}` | `subscription.billing.read` (T0) | `{subscriptions, invoices, entitlements}` |
| `GET /ops/v1/invoices?status=` | `subscription.billing.read` (T0) | Keyset page |
| `POST /ops/v1/subscribers/{id}/override` `{subscriber_type, plan_code, days}` | `subscription.override.grant` (T3) | Approval target `subscriber:{id}`, params `{"subscriber_id", "subscriber_type", "plan_code", "days"}` |
