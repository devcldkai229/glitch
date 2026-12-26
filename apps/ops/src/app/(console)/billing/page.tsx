"use client";

import { AccountLookup, DeadLetters } from "@/components/accounts";
import { Action } from "@/components/action";
import { List } from "@/components/list";
import { Need, PageHeader, Tabs } from "@/components/ui";
import { useT } from "@/i18n";
import { usePerms } from "@/lib/session";

export default function BillingPage() {
  const { t } = useT();
  const { can } = usePerms();
  const pay = can("payment.intent.read");
  const sub = can("subscription.billing.read");
  return (
    <>
      <PageHeader title={t("p.billing")} sub={t("p.billing.d")} />
      <Need any={["payment.intent.read", "subscription.billing.read", "payment.deadletter.read"]}>
        <Tabs
          tabs={[
            {
              id: "intents",
              label: t("tab.payments"),
              show: pay,
              content: () => (
                <List
                  service="payment"
                  path="intents"
                  filters={[{ name: "status", options: ["any", "PENDING", "SUCCEEDED", "FAILED", "CANCELLED", "EXPIRED", "REFUNDED"] }, { name: "owner", options: ["any", "commerce", "subscription"] }, { name: "payer", placeholder: "uuid" }]}
                  cols={[{ f: "id", href: (r) => `/billing/intents/${r.id}` }, "owner", "purpose", "payer_id", "amount_minor", "method", "state", "created_at"]}
                />
              ),
            },
            {
              id: "refunds",
              label: t("tab.refunds"),
              show: pay,
              content: () => (
                <List
                  service="payment"
                  path="refunds"
                  filters={[{ name: "status", options: ["any", "PENDING", "FAILED", "SUCCEEDED"] }]}
                  cols={["id", "intent_id", "amount_minor", "reason", "state", "attempts", "failure_code", "updated_at"]}
                  actions={(r) =>
                    r.state === "FAILED" ? (
                      <>
                        <Action name="refund.retry" vars={{ id: r.id }} />
                        <Action name="refund.settle" vars={{ id: r.id }} />
                      </>
                    ) : null
                  }
                />
              ),
            },
            {
              id: "invoices",
              label: t("tab.invoices"),
              show: sub,
              content: () => <List service="subscription" path="invoices" filters={[{ name: "status", options: ["any", "ISSUED", "PAID", "DRAFT", "VOID"] }]} cols={["invoice_number", "subscriber_type", "subscriber_id", "total_minor", "status", "issued_at", "due_at", "paid_at"]} />,
            },
            { id: "account", label: t("tab.plan"), show: sub, content: () => <AccountLookup kind="billing" /> },
            { id: "plans", label: t("tab.plans"), show: sub, content: () => <List service="subscription" path="plans" cols={["code", "name", "scope", "state", "billing_period", "price_minor"]} /> },
            { id: "dead", label: t("tab.dead"), show: can("payment.deadletter.read"), content: () => <DeadLetters service="payment" /> },
          ]}
        />
      </Need>
    </>
  );
}
