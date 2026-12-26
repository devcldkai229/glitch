"use client";

import { useParams } from "next/navigation";

import { Billing } from "@/components/accounts";
import { Action } from "@/components/action";
import { List } from "@/components/list";
import { Badge, Details, Id, PageHeader, Panel, Query, Table, Tabs } from "@/components/ui";
import { useT } from "@/i18n";
import { useOps, type Row } from "@/lib/api";
import { usePerms } from "@/lib/session";

type Community = Row & { id: string; name: string; slug: string; state: string; visibility: string; ops_hold_at: string | null; ops_delisted_at: string | null; ops_ai_disabled: boolean };

export default function CommunityPage() {
  const { t } = useT();
  const { can } = usePerms();
  const { id } = useParams<{ id: string }>();
  const q = useOps<{ community: Community; channels: Row[] }>("community", `communities/${id}`);
  return (
    <Query q={q}>
      {({ community: c, channels }) => {
        const vars = { id: c.id };
        return (
          <>
            <PageHeader
              title={c.name}
              badge={
                <>
                  <Badge value={c.state} />
                  {c.ops_hold_at && <Badge value="REMOVED" label={t("community.held")} />}
                  {c.ops_delisted_at && <Badge value="DENIED" label={t("community.delisted")} />}
                  {c.ops_ai_disabled && <Badge value="OFF" label={t("community.ai_off")} />}
                </>
              }
              sub={
                <>
                  /{c.slug} · <Id value={c.id} />
                </>
              }
            >
              <Action name={c.ops_hold_at ? "community.restore" : "community.takedown"} vars={vars} subject={c.name} />
              {(c.ops_delisted_at || c.visibility === "PUBLIC") && <Action name={c.ops_delisted_at ? "community.relist" : "community.delist"} vars={vars} subject={c.name} />}
              <Action name={c.ops_ai_disabled ? "community.ai_enable" : "community.ai_disable"} vars={vars} subject={c.name} />
              <Action name="case.new" vars={{ target_type: "community", target_id: c.id, kind: "SAFETY" }} />
            </PageHeader>
            <Panel>
              <Details row={c} fields={["owner_user_id", "visibility", "join_policy", "member_count", "primary_language", "ai_enabled", "ops_hold_at", "ops_delisted_at", "created_at"]} />
              {typeof c.description === "string" && c.description && <p className="border-t px-4 py-3 text-[13px] whitespace-pre-wrap">{c.description}</p>}
            </Panel>
            <Tabs
              tabs={[
                {
                  id: "channels",
                  label: t("tab.channels"),
                  content: () => (
                    <Panel>
                      <Table rows={channels} cols={["name", "channel_type", "visibility", "state", "message_count", "id"]} />
                    </Panel>
                  ),
                },
                { id: "members", label: t("tab.members"), show: can("community.member.read"), content: () => <List service="community" path={`communities/${c.id}/members`} cols={["user_id", "nickname", "status", "joined_at", "muted_until"]} /> },
                { id: "reports", label: t("p.reports"), show: can("messaging.report.read"), content: () => <List service="messaging" path="reports" query={{ community_id: c.id }} cols={[{ f: "id", href: (r) => `/trust-safety/reports/${r.id}` }, "reason", "reports", "state", "created_at"]} /> },
                { id: "billing", label: t("tab.plan"), show: can("subscription.billing.read"), content: () => <Billing type="COMMUNITY" id={c.id} /> },
                { id: "cases", label: t("p.cases"), content: () => <List service="identity" path="cases" query={{ target: c.id, status: "all" }} cols={["number", { f: "subject", href: (r) => `/support/cases/${r.id}` }, "status", "priority", "updated_at"]} /> },
              ]}
            />
          </>
        );
      }}
    </Query>
  );
}
