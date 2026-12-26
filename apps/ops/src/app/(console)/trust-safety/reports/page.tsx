"use client";

import { List } from "@/components/list";
import { Need, PageHeader } from "@/components/ui";
import { useT } from "@/i18n";

export default function Reports() {
  const { t } = useT();
  return (
    <>
      <PageHeader title={t("p.reports")} sub={t("p.reports.d")} />
      <Need any={["messaging.report.read"]}>
        <List
          service="messaging"
          path="reports"
          every={60_000}
          filters={[{ name: "state", options: ["OPEN", "ACTIONED", "DISMISSED"] }, { name: "community_id", placeholder: "uuid" }]}
          cols={[{ f: "id", href: (r) => `/trust-safety/reports/${r.id}` }, "reason", "reports", "state", "author_user_id", "community_id", "created_at"]}
        />
      </Need>
    </>
  );
}
