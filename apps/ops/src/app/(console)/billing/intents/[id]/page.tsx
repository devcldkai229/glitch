"use client";

import { useParams } from "next/navigation";

import { Action } from "@/components/action";
import { Badge, Details, Id, money, PageHeader, Panel, Query, Table } from "@/components/ui";
import { useT } from "@/i18n";
import { useOps, type Row } from "@/lib/api";

type Intent = Row & { id: string; state: string; amount_minor: number; currency: string };

export default function IntentPage() {
  const { t, locale } = useT();
  const { id } = useParams<{ id: string }>();
  const q = useOps<{ intent: Intent; transitions: Row[]; refunds: Row[] }>("payment", `intents/${id}`);
  return (
    <Query q={q}>
      {({ intent: p, transitions, refunds }) => {
        const amount = money(p.amount_minor, p.currency, locale);
        return (
          <>
            <PageHeader title={amount} badge={<Badge value={p.state} />} sub={<Id value={p.id} />}>
              {p.state === "SUCCEEDED" && <Action name="refund.create" vars={{ id: p.id }} subject={amount} />}
              <Action name="case.new" vars={{ target_type: "intent", target_id: p.id, kind: "PAYMENT" }} />
            </PageHeader>
            <Panel>
              <Details row={p} fields={["payer_id", "owner", "owner_ref", "purpose", "description", "method", "provider_ref", "card_brand", "card_last4", "link_state", "failure_code", "late_success", "created_at", "updated_at"]} />
            </Panel>
            <Panel title={t("tab.refunds")}>
              <Table
                rows={refunds.map((r) => ({ ...r, currency: p.currency }))}
                cols={["id", "amount_minor", "reason", "state", "attempts", "failure_code", "updated_at"]}
                actions={(r) =>
                  r.state === "FAILED" ? (
                    <>
                      <Action name="refund.retry" vars={{ id: r.id }} />
                      <Action name="refund.settle" vars={{ id: r.id }} />
                    </>
                  ) : null
                }
              />
            </Panel>
            <Panel title={t("history")}>
              <Table rows={transitions} cols={["created_at", "from_state", "to_state", "source", "reason"]} />
            </Panel>
          </>
        );
      }}
    </Query>
  );
}
