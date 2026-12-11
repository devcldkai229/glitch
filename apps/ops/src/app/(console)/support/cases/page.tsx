"use client";

import { useRouter } from "next/navigation";

import { Action } from "@/components/action";
import { List } from "@/components/list";
import { PageHeader } from "@/components/ui";
import { useT } from "@/i18n";
import { CASE_STATUSES } from "@/lib/actions";

export default function Cases() {
  const { t } = useT();
  const router = useRouter();
  return (
    <>
      <PageHeader title={t("p.cases")} sub={t("p.cases.d")}>
        <Action name="case.new" vars={{}} onDone={(o) => o.body.id && router.push(`/support/cases/${o.body.id}`)} />
      </PageHeader>
      <List
        service="identity"
        path="cases"
        every={60_000}
        filters={[{ name: "status", options: ["open", "all", ...CASE_STATUSES] }, { name: "assignee", options: ["any", "me", "none"] }, { name: "target", placeholder: "id" }]}
        cols={["number", { f: "subject", href: (r) => `/support/cases/${r.id}` }, "kind", "priority", "status", "assignee_name", "opened_by_name", "updated_at"]}
        actions={(r) => (r.assignee_id ? null : <Action name="case.take" vars={{ id: r.id }} />)}
      />
    </>
  );
}
