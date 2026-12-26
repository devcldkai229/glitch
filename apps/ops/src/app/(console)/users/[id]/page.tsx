"use client";

import { useParams } from "next/navigation";
import { useEffect, useState } from "react";

import { Billing, Wallet } from "@/components/accounts";
import { Action } from "@/components/action";
import { List } from "@/components/list";
import { Badge, Button, Details, Id, PageHeader, Panel, Query, Table, Tabs } from "@/components/ui";
import { useT } from "@/i18n";
import { useOps, type Row } from "@/lib/api";
import { usePerms } from "@/lib/session";

type User = Row & { id: string; handle: string; display_name: string; status: string; version: number; email_masked: string | null; auth: Row; sessions: { active: number }; actions: Row[] };

/** The full email, for a minute, after a reason and a fresh MFA. */
function Email({ user }: { user: User }) {
  const { t } = useT();
  const [email, setEmail] = useState("");
  useEffect(() => {
    if (!email) return;
    const timer = setTimeout(() => setEmail(""), 60_000);
    return () => clearTimeout(timer);
  }, [email]);
  return (
    <div className="flex flex-wrap items-center gap-3 border-t px-4 py-3 text-[13px]">
      <span className="text-muted">Email</span>
      <span className="font-mono">{email || user.email_masked || "—"}</span>
      {email ? (
        <Button onClick={() => setEmail("")}>{t("hide")}</Button>
      ) : (
        user.email_masked && <Action name="user.reveal" vars={{ id: user.id }} subject={`@${user.handle}`} onDone={(o) => setEmail(String(o.body.email ?? ""))} />
      )}
    </div>
  );
}

export default function UserPage() {
  const { t } = useT();
  const { can } = usePerms();
  const { id } = useParams<{ id: string }>();
  const q = useOps<User>("identity", `users/${id}`);
  return (
    <Query q={q}>
      {(u) => {
        const vars = { id: u.id, version: u.version };
        const subject = `@${u.handle}`;
        return (
          <>
            <PageHeader title={`${u.display_name} @${u.handle}`} badge={<Badge value={u.status} />} sub={<Id value={u.id} />}>
              <Action name="user.revoke" vars={vars} subject={subject} />
              {u.status === "ACTIVE" && <Action name="user.suspend" vars={vars} subject={subject} />}
              {u.status === "SUSPENDED" && <Action name="user.unsuspend" vars={vars} subject={subject} />}
              {(u.status === "ACTIVE" || u.status === "SUSPENDED") && <Action name="user.disable" vars={vars} subject={subject} />}
              <Action name="case.new" vars={{ target_type: "user", target_id: u.id, kind: "ACCOUNT" }} />
            </PageHeader>
            <Panel>
              <Details
                row={{ ...u, ...u.auth, active_sessions: u.sessions.active }}
                fields={["status_reason", "status_changed_at", "created_at", "last_seen_at", "providers", "email_verified", "locked_until", "active_sessions"]}
              />
              <Email user={u} />
            </Panel>
            <Tabs
              tabs={[
                {
                  id: "actions",
                  label: t("tab.ops"),
                  content: () => (
                    <Panel>
                      <Table rows={u.actions} cols={["at", "action", "reason_code", "reason_note", "actor_id"]} />
                    </Panel>
                  ),
                },
                { id: "cases", label: t("p.cases"), content: () => <List service="identity" path="cases" query={{ target: u.id, status: "all" }} cols={["number", { f: "subject", href: (r) => `/support/cases/${r.id}` }, "status", "priority", "updated_at"]} /> },
                { id: "wallet", label: t("tab.wallet"), show: can("commerce.wallet.read"), content: () => <Wallet userId={u.id} /> },
                { id: "billing", label: t("tab.plan"), show: can("subscription.billing.read"), content: () => <Billing type="USER" id={u.id} /> },
                { id: "payments", label: t("tab.payments"), show: can("payment.intent.read"), content: () => <List service="payment" path="intents" query={{ payer: u.id }} cols={[{ f: "id", href: (r) => `/billing/intents/${r.id}` }, "owner", "amount_minor", "method", "state", "created_at"]} /> },
                { id: "glints", label: "Glints", show: can("publishing.glint.read"), content: () => <List service="publishing" path="glints" query={{ author: u.id }} cols={[{ f: "id", href: (r) => `/content/${r.id}` }, "title", "caption", "state", "published_at"]} /> },
              ]}
            />
          </>
        );
      }}
    </Query>
  );
}
