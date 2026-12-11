"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";

import { Action } from "./action";
import { List } from "./list";
import { Badge, Button, Details, Empty, Panel, Query, Table, Tile, useFieldLabel } from "./ui";
import { useT } from "@/i18n";
import { useOps, type Row } from "@/lib/api";

const UUID = /^[0-9a-f-]{36}$/i;

/** A user's Flares wallet: balance, ledger, gifts. */
export function Wallet({ userId }: { userId: string }) {
  const { t, locale } = useT();
  const q = useOps<{ account: Row; balance: number; recent_entries: Row[]; gift_sends: Row[] }>("commerce", `wallets/${userId}`);
  return (
    <Query q={q}>
      {(d) => (
        <>
          <div className="mb-4 grid gap-3 sm:grid-cols-3">
            <Tile label={t("wallet.balance")} value={d.balance.toLocaleString(locale)} sub={String(d.account.unit_code)} />
          </div>
          <Panel title={t("wallet.gifts")}>
            <Table
              rows={d.gift_sends}
              cols={["id", "gift_sku", "quantity", "total_units", "recipient_id", "broadcast_id", "state", "created_at"]}
              actions={(r) => (r.state === "REFUNDED" ? null : <Action name="gift.refund" vars={{ id: r.id }} subject={String(r.gift_sku)} />)}
            />
          </Panel>
          <Panel title={t("wallet.ledger")}>
            <Table rows={d.recent_entries} cols={["created_at", "business_type", "delta_units", "unit_code", "business_id"]} />
          </Panel>
        </>
      )}
    </Query>
  );
}

/** A subscriber's plan, invoices and entitlements. */
export function Billing({ type, id }: { type: "USER" | "COMMUNITY"; id: string }) {
  const { t } = useT();
  const q = useOps<{ subscriptions: Row[]; invoices: Row[]; entitlements: Row[] }>("subscription", `billing/${type}/${id}`);
  return (
    <Query q={q}>
      {(d) => (
        <>
          <Panel title={t("plan.subscriptions")} actions={<Action name="plan.override" vars={{ id, subscriber_type: type }} subject={id.slice(0, 8)} />}>
            <Table rows={d.subscriptions} cols={["plan", "status", "started_at", "current_period_end", "cancel_at_period_end", "grace_until"]} empty={t("plan.none")} />
          </Panel>
          <Panel title={t("tab.invoices")}>
            <Table rows={d.invoices} cols={["invoice_number", "total_minor", "status", "issued_at", "due_at", "paid_at"]} />
          </Panel>
          <Panel title={t("plan.entitlements")}>
            <Table rows={d.entitlements.map((e) => ({ ...e, id: e.feature_key }))} cols={["feature_key", "allowed", "hard_limit", "expires_at"]} />
          </Panel>
        </>
      )}
    </Query>
  );
}

function Gift({ id }: { id: string }) {
  const q = useOps<Row>("commerce", `gift-sends/${id}`);
  return (
    <Query q={q}>
      {(g) => (
        <Panel
          title={String(g.gift_name)}
          actions={
            <>
              <Badge value={String(g.state)} />
              {g.state !== "REFUNDED" && <Action name="gift.refund" vars={{ id: g.id }} subject={String(g.gift_name)} />}
            </>
          }
        >
          <Details row={g} fields={["sender_id", "recipient_id", "broadcast_id", "gift_sku", "quantity", "unit_price", "total_units", "ledger_transaction_id", "refund_transaction_id", "created_at", "updated_at"]} />
        </Panel>
      )}
    </Query>
  );
}

/** Find a wallet, a subscriber or a gift by its id (?id=). */
export function AccountLookup({ kind }: { kind: "wallet" | "billing" | "gift" }) {
  const { t } = useT();
  const label = useFieldLabel();
  const params = useSearchParams();
  const pathname = usePathname();
  const router = useRouter();
  const id = params.get("id") ?? "";
  const type = params.get("type") === "COMMUNITY" ? "COMMUNITY" : "USER";
  return (
    <>
      <Panel>
        <form
          className="flex flex-wrap items-end gap-3 p-4"
          onSubmit={(e) => {
            e.preventDefault();
            const f = new FormData(e.currentTarget);
            const next = new URLSearchParams({ tab: kind === "billing" ? "account" : kind, id: String(f.get("id")).trim() });
            if (kind === "billing") next.set("type", String(f.get("type")));
            router.replace(`${pathname}?${next}`, { scroll: false });
          }}
        >
          {kind === "billing" && (
            <label className="text-xs text-muted">
              {label("subscriber_type")}
              <select name="type" defaultValue={type} className="field mt-1">
                <option>USER</option>
                <option>COMMUNITY</option>
              </select>
            </label>
          )}
          <label className="min-w-72 grow text-xs text-muted sm:max-w-md">
            {t(`lookup.${kind}`)}
            <input key={id} name="id" required pattern="[0-9a-fA-F\-]{36}" defaultValue={id} className="field mt-1 font-mono" autoComplete="off" />
          </label>
          <Button type="submit" variant="primary" className="h-9">
            {t("search")}
          </Button>
        </form>
      </Panel>
      {!UUID.test(id) ? <Empty>{t("lookup.hint")}</Empty> : kind === "wallet" ? <Wallet userId={id} /> : kind === "gift" ? <Gift id={id} /> : <Billing type={type} id={id} />}
    </>
  );
}

/** Events a relay gave up on; replaying is safe, consumers deduplicate. */
export function DeadLetters({ service }: { service: "payment" | "commerce" }) {
  const { t } = useT();
  return (
    <List
      service={service}
      path="dead-letters"
      title={t("tab.dead")}
      cols={["event_id", "event_type", "attempts", "created_at"]}
      actions={(r) => <Action name={`${service}.replay`} vars={{ event_ids: [r.event_id] }} subject={String(r.event_type)} />}
      empty={t("dead.none")}
    />
  );
}
