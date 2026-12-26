"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";

import { ApprovalCard } from "@/components/approvals";
import { Button, Empty, Need, PageHeader, Panel, Query } from "@/components/ui";
import { useT } from "@/i18n";
import type { Approval } from "@/lib/actions";
import { useOpsList } from "@/lib/api";
import { APPROVALS } from "@/lib/nav";

const STATUSES = ["PENDING", "APPROVED", "EXECUTED", "EXECUTION_FAILED", "REJECTED", "EXPIRED", "CANCELLED"];

function Approvals() {
  const { t } = useT();
  const params = useSearchParams();
  const pathname = usePathname();
  const router = useRouter();
  const status = params.get("status") ?? "PENDING";
  const mine = params.get("mine") === "true";
  const q = useOpsList("identity", `approvals?limit=20&status=${encodeURIComponent(status)}${mine ? "&mine=true" : ""}`, { every: 30_000 });
  const set = (s: string, m: boolean) => router.replace(`${pathname}?status=${s}${m ? "&mine=true" : ""}`, { scroll: false });
  const rows = (q.data?.pages.flatMap((p) => p.items) ?? []) as unknown as Approval[];
  return (
    <Panel
      title={
        <select aria-label={t("f.status")} className="field w-auto" value={status} onChange={(e) => set(e.target.value, mine)}>
          {STATUSES.map((s) => (
            <option key={s} value={s}>
              {t(`s.${s}`)}
            </option>
          ))}
        </select>
      }
      actions={
        <label className="flex items-center gap-2 text-[13px]">
          <input type="checkbox" checked={mine} onChange={(e) => set(status, e.target.checked)} /> {t("approvals.mine")}
        </label>
      }
    >
      <Query q={q}>{() => (rows.length ? rows.map((a) => <ApprovalCard key={a.id} a={a} />) : <Empty>{t("empty")}</Empty>)}</Query>
      {q.hasNextPage && (
        <div className="border-t p-3 text-center">
          <Button onClick={() => void q.fetchNextPage()}>{t("more")}</Button>
        </div>
      )}
    </Panel>
  );
}

export default function ApprovalsPage() {
  const { t } = useT();
  return (
    <>
      <PageHeader title={t("p.approvals")} sub={t("p.approvals.d")} />
      <Need any={APPROVALS}>
        <Approvals />
      </Need>
    </>
  );
}
