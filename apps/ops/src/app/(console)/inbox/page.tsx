"use client";

import { Action } from "@/components/action";
import { ApprovalCard } from "@/components/approvals";
import { List } from "@/components/list";
import { Empty, PageHeader, Panel, Query } from "@/components/ui";
import { useT } from "@/i18n";
import { APPROVER, type Approval } from "@/lib/actions";
import { useOps } from "@/lib/api";
import { APPROVALS } from "@/lib/nav";
import { usePerms } from "@/lib/session";

/** Requests this operator can decide now, and their own that were approved. */
function MyApprovals() {
  const { t } = useT();
  const { me } = usePerms();
  const pending = useOps<{ items: Approval[] }>("identity", "approvals?status=PENDING&limit=50", { every: 30_000 });
  const ready = useOps<{ items: Approval[] }>("identity", "approvals?status=APPROVED&mine=true&limit=50", { every: 30_000 });
  return (
    <Panel title={t("inbox.approvals")}>
      <Query q={ready}>{(d) => d.items.map((a) => <ApprovalCard key={a.id} a={a} />)}</Query>
      <Query q={pending}>
        {(d) => {
          const todo = d.items.filter((a) => a.requester_id !== me.staff_id && me.approves.includes(APPROVER[a.action]));
          return todo.length ? todo.map((a) => <ApprovalCard key={a.id} a={a} />) : <Empty>{t("inbox.none")}</Empty>;
        }}
      </Query>
    </Panel>
  );
}

export default function Inbox() {
  const { t } = useT();
  const { can, any } = usePerms();
  return (
    <>
      <PageHeader title={t("p.inbox")} sub={t("p.inbox.d")} />
      {any(APPROVALS) && <MyApprovals />}
      {can("messaging.report.read") && (
        <List
          service="messaging"
          path="reports"
          title={t("tile.reports")}
          every={60_000}
          cols={[{ f: "id", href: (r) => `/trust-safety/reports/${r.id}` }, "reason", "reports", "community_id", "created_at"]}
          empty={t("inbox.none")}
        />
      )}
      {can("payment.refund.retry") && (
        <List
          service="payment"
          path="refunds"
          query={{ status: "FAILED" }}
          title={t("tile.refunds")}
          cols={["id", "intent_id", "amount_minor", "failure_code", "attempts", "updated_at"]}
          actions={(r) => <Action name="refund.retry" vars={{ id: r.id }} />}
          empty={t("inbox.none")}
        />
      )}
      <List
        service="identity"
        path="cases"
        query={{ assignee: "none" }}
        title={t("tile.free_cases")}
        cols={["number", { f: "subject", href: (r) => `/support/cases/${r.id}` }, "kind", "priority", "created_at"]}
        actions={(r) => <Action name="case.take" vars={{ id: r.id }} />}
        empty={t("inbox.none")}
      />
    </>
  );
}
