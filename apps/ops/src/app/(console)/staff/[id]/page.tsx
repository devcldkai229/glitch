"use client";

import { useParams } from "next/navigation";

import { Action } from "@/components/action";
import { List } from "@/components/list";
import { Badge, Details, Id, Need, PageHeader, Panel, Query, Table, Tabs } from "@/components/ui";
import { useT } from "@/i18n";
import { useOps, type Row } from "@/lib/api";
import { usePerms } from "@/lib/session";

type Staff = Row & { id: string; display_name: string; status: string; roles: Row[] };

function StaffDetail() {
  const { t } = useT();
  const { me, can } = usePerms();
  const { id } = useParams<{ id: string }>();
  const q = useOps<Staff>("identity", `staff/${id}`);
  const sessions = useOps<{ items: Row[] }>("identity", `staff/${id}/sessions`);
  return (
    <Query q={q}>
      {(s) => {
        const vars = { id: s.id };
        return (
          <>
            <PageHeader title={s.display_name} badge={<Badge value={s.status} />} sub={<Id value={s.id} />}>
              {s.id !== me.staff_id && (
                <>
                  <Action name="staff.roles" vars={vars} subject={s.display_name} />
                  <Action name="staff.mfa" vars={vars} subject={s.display_name} />
                  <Action name="staff.status" vars={vars} subject={s.display_name} />
                </>
              )}
              <Action name="staff.sessions" vars={vars} subject={s.display_name} />
            </PageHeader>
            <Panel>
              <Details row={s} fields={["email_masked", "mfa", "last_login_at"]} />
            </Panel>
            <Tabs
              tabs={[
                {
                  id: "roles",
                  label: t("f.roles"),
                  content: () => (
                    <Panel>
                      <Table rows={s.roles.map((r, i) => ({ ...r, id: String(i) }))} cols={[{ f: "role", render: (r) => t(`role.${r.role}`) }, "granted_at", "expires_at", "revoked_at"]} />
                    </Panel>
                  ),
                },
                {
                  id: "sessions",
                  label: t("f.sessions"),
                  content: () => (
                    <Panel>
                      <Query q={sessions}>
                        {(d) => (
                          <Table
                            rows={d.items.map((x) => ({ ...x, id: x.sid }))}
                            cols={["created_at", "last_seen_at", "mfa_at", "amr", "revoked_at", "revoke_reason"]}
                            actions={(r) => (r.revoked_at ? null : <Action name="staff.sessions" vars={{ id: s.id, sid: r.sid }} />)}
                          />
                        )}
                      </Query>
                    </Panel>
                  ),
                },
                { id: "audit", label: t("p.audit"), show: can("audit.log.read_all"), content: () => <List service="identity" path="audit" query={{ actor: s.id }} cols={["at", "action", "target_type", "target_id", "outcome", "reason_code"]} /> },
              ]}
            />
          </>
        );
      }}
    </Query>
  );
}

export default function StaffPage() {
  return (
    <Need any={["identity.staff.read"]}>
      <StaffDetail />
    </Need>
  );
}
