"use client";

import { useParams } from "next/navigation";

import { ApprovalCard } from "@/components/approvals";
import { Id, PageHeader, Panel, Query } from "@/components/ui";
import { useT } from "@/i18n";
import type { Approval } from "@/lib/actions";
import { useOps } from "@/lib/api";

export default function ApprovalPage() {
  const { t } = useT();
  const { id } = useParams<{ id: string }>();
  const q = useOps<Approval>("identity", `approvals/${id}`, { every: 30_000 });
  return (
    <>
      <PageHeader title={t("p.approvals")} sub={<Id value={id} />} />
      <Panel>
        <Query q={q}>{(a) => <ApprovalCard a={a} />}</Query>
      </Panel>
    </>
  );
}
