"use client";

import { useState } from "react";

import { ActionDialog, type Outcome } from "./action";
import { Badge, Button, Id, Time, Value } from "./ui";
import { useT } from "@/i18n";
import { actionOf, APPROVER, type Approval } from "@/lib/actions";
import { act, type Row } from "@/lib/api";
import { usePerms } from "@/lib/session";

/** Save an approved audit export as a file. */
function download(name: string, body: unknown) {
  const url = URL.createObjectURL(new Blob([JSON.stringify(body, null, 2)], { type: "application/json" }));
  const a = Object.assign(document.createElement("a"), { href: url, download: name });
  a.click();
  URL.revokeObjectURL(url);
}

/** One approval request: what it would do in full, and what this operator may do with it. */
export function ApprovalCard({ a }: { a: Approval }) {
  const { t, has } = useT();
  const { me, can } = usePerms();
  const [open, setOpen] = useState<"approve" | "reject" | "cancel" | "execute" | null>(null);
  const what = actionOf(a);
  const mine = a.requester_id === me.staff_id;
  const approves = !mine && a.status === "PENDING" && me.approves.some((p) => APPROVER[a.action] === p);

  const write = (path: string, body: unknown) => (ctx: { reason: string; note?: string; caseId?: string; key: string }): Promise<Outcome> =>
    act("identity", "POST", `approvals/${a.id}/${path}`, path === "decision" ? { ...(body as object), note: ctx.note ?? "" } : body, { ...ctx, version: path === "decision" ? a.version : undefined });

  return (
    <article className="border-b p-4 last:border-0">
      <div className="flex flex-wrap items-center gap-2">
        <Badge value={a.status} />
        <h3 className="font-semibold">{what && has(`a.${what.name}`) ? t(`a.${what.name}`) : a.action}</h3>
        <code className="text-xs text-muted">{a.target_ref}</code>
        <span className="ml-auto text-xs text-muted">
          {t("expires")} <Time value={a.expires_at} />
        </span>
      </div>
      <dl className="my-2 flex flex-wrap gap-x-6 gap-y-1 text-[13px]">
        {Object.entries(a.params_summary ?? {}).map(([k]) => (
          <div key={k} className="flex gap-1.5">
            <dt className="text-muted">{k}:</dt>
            <dd>
              <Value name={k} row={a.params_summary as Row} />
            </dd>
          </div>
        ))}
        <div className="flex gap-1.5">
          <dt className="text-muted">{t("reason")}:</dt>
          <dd>
            {t(`r.${a.reason_code}`)}
            {a.reason_note ? ` · ${a.reason_note}` : ""}
          </dd>
        </div>
        <div className="flex gap-1.5">
          <dt className="text-muted">{t("requester")}:</dt>
          <dd>{mine ? t("you") : <Id value={a.requester_id} />}</dd>
        </div>
        {a.decision_note && (
          <div className="flex gap-1.5">
            <dt className="text-muted">{t("note")}:</dt>
            <dd>{a.decision_note}</dd>
          </div>
        )}
      </dl>
      <div className="flex flex-wrap gap-2">
        {approves && (
          <>
            <Button variant="primary" onClick={() => setOpen("approve")}>
              {t("a.approval.approve")}
            </Button>
            <Button variant="danger" onClick={() => setOpen("reject")}>
              {t("a.approval.reject")}
            </Button>
          </>
        )}
        {mine && a.status === "APPROVED" && what && can(a.action) && (
          <Button variant="primary" onClick={() => setOpen("execute")}>
            {t("approval.execute")}
          </Button>
        )}
        {mine && a.status === "PENDING" && <Button onClick={() => setOpen("cancel")}>{t("a.approval.cancel")}</Button>}
      </div>
      {open === "execute" && what && (
        <ActionDialog
          name={what.name}
          vars={what.vars}
          subject={a.target_ref}
          approval={{ id: a.id, reason_code: a.reason_code }}
          onClose={() => setOpen(null)}
          onDone={(o) => what.name === "audit.export" && download(`audit-${a.params_summary.service}-${a.id.slice(0, 8)}.json`, o.body)}
        />
      )}
      {open && open !== "execute" && (
        <ActionDialog
          name={`approval.${open}`}
          vars={{}}
          subject={what ? t(`a.${what.name}`) : a.action}
          tier={open === "cancel" ? 1 : 2}
          run={open === "cancel" ? write("cancel", {}) : write("decision", { decision: open === "approve" ? "APPROVE" : "REJECT" })}
          onClose={() => setOpen(null)}
        />
      )}
    </article>
  );
}
