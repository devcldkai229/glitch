"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";

import { List } from "@/components/list";
import { ErrorState, PageHeader, Panel, Tile, useErrorText } from "@/components/ui";
import { useT } from "@/i18n";
import { call, useOps, type ApiError, type PageBody } from "@/lib/api";
import { APPROVALS, NAV } from "@/lib/nav";
import { usePerms } from "@/lib/session";

type Health = { items: { service: string; status: string }[] };

/** "50+" when the first page is full. */
const count = (d?: PageBody) => (d ? `${d.items.length}${d.next_cursor ? "+" : ""}` : "…");

function CountTile({ service, path, label, href, alarm }: { service: string; path: string; label: string; href: string; alarm?: boolean }) {
  const errorText = useErrorText();
  const q = useOps<PageBody>(service, path, { every: 60_000 });
  const tone = !q.data ? undefined : q.data.items.length === 0 ? "ok" : alarm ? "bad" : "warn";
  return <Tile label={label} href={href} value={q.error ? "—" : count(q.data)} sub={q.error ? errorText(q.error) : undefined} tone={tone} />;
}

function HealthTile() {
  const { t } = useT();
  const q = useQuery<Health, ApiError>({ queryKey: ["health"], queryFn: async () => (await call<Health>("/api/platform/health")).body });
  if (q.error)
    return (
      <Panel>
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      </Panel>
    );
  const down = q.data?.items.filter((x) => x.status !== "UP") ?? [];
  return (
    <Tile
      label={t("p.health")}
      href="/health"
      value={q.data ? `${q.data.items.length - down.length}/${q.data.items.length}` : "…"}
      sub={down.map((x) => x.service).join(", ") || undefined}
      tone={q.data ? (down.length ? "bad" : "ok") : undefined}
    />
  );
}

export default function Overview() {
  const { t } = useT();
  const { me, can, any } = usePerms();
  return (
    <>
      <PageHeader title={t("hello", { name: me.display_name })} sub={me.roles.map((r) => t(`role.${r}`)).join(" · ")} />
      <div className="mb-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <CountTile service="identity" path="cases?assignee=me" label={t("tile.my_cases")} href="/support/cases?assignee=me" />
        <CountTile service="identity" path="cases?assignee=none" label={t("tile.free_cases")} href="/support/cases?assignee=none" />
        {any(APPROVALS) && <CountTile service="identity" path="approvals?status=PENDING&limit=50" label={t("tile.approvals")} href="/access/approvals" />}
        {can("messaging.report.read") && <CountTile service="messaging" path="reports" label={t("tile.reports")} href="/trust-safety/reports" />}
        {can("broadcast.live.read") && <CountTile service="broadcast" path="broadcasts" label={t("tile.live")} href="/live" />}
        {can("payment.intent.read") && <CountTile service="payment" path="refunds?status=FAILED" label={t("tile.refunds")} href="/billing?tab=refunds&status=FAILED" alarm />}
        {can("payment.deadletter.read") && <CountTile service="payment" path="dead-letters" label={t("tile.dead", { service: "Payment" })} href="/billing?tab=dead" alarm />}
        {can("commerce.deadletter.read") && <CountTile service="commerce" path="dead-letters" label={t("tile.dead", { service: "Commerce" })} href="/commerce?tab=dead" alarm />}
        {can("platform.health.read") && <HealthTile />}
      </div>
      <Panel title={t("areas")}>
        <ul className="grid sm:grid-cols-2 lg:grid-cols-3">
          {NAV.filter((n) => n.href !== "/" && any(n.any)).map(({ href, key, icon: Icon }) => (
            <li key={href}>
              <Link href={href} className="flex gap-3 rounded-md p-4 hover:bg-surface-2">
                <Icon className="mt-0.5 size-4 shrink-0 text-accent" aria-hidden />
                <span>
                  <span className="block font-semibold">{t(`p.${key}`)}</span>
                  <span className="text-[13px] text-muted">{t(`p.${key}.d`)}</span>
                </span>
              </Link>
            </li>
          ))}
        </ul>
      </Panel>
      <List service="identity" path="cases" query={{ assignee: "me" }} title={t("tile.my_cases")} cols={["number", { f: "subject", href: (r) => `/support/cases/${r.id}` }, "kind", "priority", "status", "updated_at"]} />
    </>
  );
}
