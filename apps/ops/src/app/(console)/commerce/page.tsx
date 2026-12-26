"use client";

import { AccountLookup, DeadLetters } from "@/components/accounts";
import { Action } from "@/components/action";
import { List } from "@/components/list";
import { Badge, Need, PageHeader, Panel, Query, Table, Tabs, Tile } from "@/components/ui";
import { useT } from "@/i18n";
import { useOps, type Row } from "@/lib/api";
import { usePerms } from "@/lib/session";

function Reconciliation() {
  const { t } = useT();
  const q = useOps<{ accounts: number; mismatches: Row[]; imbalance: unknown }>("commerce", "reconciliation");
  return (
    <Query q={q}>
      {(d) => (
        <>
          <div className="mb-4 grid gap-3 sm:grid-cols-3">
            <Tile label={t("recon.accounts")} value={d.accounts.toLocaleString()} />
            <Tile label={t("recon.mismatches")} value={d.mismatches.length} tone={d.mismatches.length ? "bad" : "ok"} />
            <Tile label={t("recon.imbalance")} value={typeof d.imbalance === "number" ? d.imbalance.toLocaleString() : JSON.stringify(d.imbalance)} />
          </div>
          <Panel title={t("recon.mismatches")}>
            <Table rows={d.mismatches} cols={["account_id", "cached", "entries"]} empty={t("recon.ok")} />
          </Panel>
        </>
      )}
    </Query>
  );
}

export default function CommercePage() {
  const { t } = useT();
  const { can } = usePerms();
  const wallet = can("commerce.wallet.read");
  const catalog = can("cosmetics.catalog.read");
  return (
    <>
      <PageHeader title={t("p.commerce")} sub={t("p.commerce.d")} />
      <Need any={["commerce.wallet.read", "commerce.deadletter.read", "cosmetics.catalog.read"]}>
        <Tabs
          tabs={[
            { id: "wallet", label: t("tab.wallet"), show: wallet, content: () => <AccountLookup kind="wallet" /> },
            { id: "gift", label: t("tab.gift"), show: wallet, content: () => <AccountLookup kind="gift" /> },
            { id: "recon", label: t("tab.recon"), show: can("commerce.reconciliation.read"), content: () => <Reconciliation /> },
            {
              id: "items",
              label: t("tab.items"),
              show: catalog,
              content: () => (
                <List
                  service="cosmetics"
                  path="items"
                  filters={[{ name: "q" }, { name: "status", options: ["any", "PUBLISHED", "DRAFT", "RETIRED", "REVOKED"] }]}
                  cols={["slug", "name_en", "kind", "rarity", "status", "collection", "owners", "updated_at"]}
                  actions={(r) => (r.status === "PUBLISHED" ? <Action name="item.retire" vars={{ id: r.id }} subject={String(r.slug)} /> : null)}
                />
              ),
            },
            {
              id: "designers",
              label: t("tab.designers"),
              show: catalog,
              content: () => (
                <List
                  service="cosmetics"
                  path="designers"
                  title={t("tab.designers")}
                  toolbar={<Action name="designer.grant" vars={{}} />}
                  cols={["user_id", "granted_by", "created_at", { f: "status", render: (r) => <Badge value={r.revoked_at ? "DISABLED" : "ACTIVE"} /> }]}
                  actions={(r) => (r.revoked_at ? null : <Action name="designer.revoke" vars={{ user_id: r.user_id }} />)}
                />
              ),
            },
            { id: "dead", label: t("tab.dead"), show: can("commerce.deadletter.read"), content: () => <DeadLetters service="commerce" /> },
          ]}
        />
      </Need>
    </>
  );
}
