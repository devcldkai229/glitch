"use client";

import type { ReactNode } from "react";

import { Action } from "@/components/action";
import { FlagTable, valueOf, type FlagState } from "@/components/flags";
import { List } from "@/components/list";
import { Badge, Need, PageHeader, Panel, Query, Table, Tabs } from "@/components/ui";
import { useT } from "@/i18n";
import { AI_FEATURES } from "@/lib/actions";
import { useOps, type Row } from "@/lib/api";
import { usePerms } from "@/lib/session";

const AI_SERVICES = ["search", "qa", "catchup", "interpreter", "voice-memory", "lens", "moderation"];

function Switches({ d }: { d: FlagState }) {
  const { t } = useT();
  const all = valueOf(d, "ai.enabled") !== false;
  return (
    <>
      <Panel title={t("ai.master")} actions={all ? <Action name="ai.stop_all" vars={{ value: false }} /> : <Action name="ai.start_all" vars={{ value: null }} />}>
        <p className="flex items-center gap-3 p-4 text-[13px]">
          <Badge value={all ? "ON" : "OFF"} /> {t("ai.master.d")}
        </p>
      </Panel>
      <Panel title={t("ai.features")}>
        <FlagTable
          state={d}
          keys={AI_FEATURES.map((f) => `ai.feature.${f}`)}
          actions={(key, on) => <Action name={on ? "ai.stop" : "ai.start"} vars={{ name: key.slice("ai.feature.".length), value: on ? false : null }} subject={t(`k.${key}`)} />}
        />
      </Panel>
      <Panel title={t("ai.providers")}>
        <FlagTable
          state={d}
          keys={["ai.provider.ollama", "ai.provider.meta"]}
          actions={(key, on) => (
            <Action name="ai.provider" vars={{ name: key.slice("ai.provider.".length), value: on ? false : null }} subject={t("config.to", { key: t(`k.${key}`), value: t(on ? "off" : "on") })} />
          )}
        />
      </Panel>
    </>
  );
}

function Scopes({ d }: { d: FlagState }) {
  const { t } = useT();
  const rows = d.overrides.filter((o) => o.key.startsWith("ai.feature.") && o.scope_type !== "global");
  return (
    <Panel title={t("ai.scopes")} actions={(["lens", "interpreter", "voice_memory"] as const).map((f) => <Action key={f} name={`ai.scope.${f}`} vars={{ value: false }} />)}>
      <p className="border-b px-4 py-3 text-[13px] text-muted">{t("ai.scopes.d")}</p>
      <Table
        rows={rows.map((o) => ({ ...o, id: `${o.key}:${o.scope_id}`, now: o.value === false ? "OFF" : "ON" }))}
        cols={[{ f: "key", render: (r) => t(`k.${r.key}`) }, "scope_type", "scope_id", { f: "now", render: (r) => <Badge value={String(r.now)} /> }, "updated_by_name", "updated_at"]}
        actions={(r) => (
          <Action name={`ai.scope.${String(r.key).slice("ai.feature.".length)}`} vars={{ value: null, scope_type: r.scope_type, scope_id: r.scope_id }} subject={t("remove_override")} />
        )}
      />
    </Panel>
  );
}

function Budgets({ d }: { d: FlagState }) {
  const { t } = useT();
  const { can } = usePerms();
  const rows = d.overrides.filter((o) => o.key === "ai.budget.monthly_tokens");
  return (
    <Panel title={t("ai.budgets")} actions={<Action name="ai.budget" vars={{}} />}>
      <p className="border-b px-4 py-3 text-[13px] text-muted">{t("ai.budgets.d")}</p>
      <Table
        rows={rows.map((o) => ({ ...o, id: o.scope_id || "global" }))}
        cols={["scope_type", "scope_id", "value", "updated_by_name", "updated_at"]}
        actions={can("ai.budget.adjust") ? (r) => <Action name="ai.override_remove" vars={{ scope_type: r.scope_type, scope_id: r.scope_id }} /> : undefined}
      />
    </Panel>
  );
}

function Usage({ service }: { service: string }) {
  const { t } = useT();
  const q = useOps<{ stopped: boolean; routing: string; profiles: { name: string; chain: string[] }[]; budgets: Row[] }>(service, "usage");
  return (
    <Panel title={t(`k.ai.feature.${service.replace("-", "_")}`)}>
      <Query q={q}>
        {(d) => (
          <>
            <div className="flex flex-wrap items-center gap-3 p-4 text-[13px]">
              <Badge value={d.stopped ? "OFF" : "ON"} />
              <span className="text-muted">
                {t("k.ai.policy.routing")}: {t(`s.${d.routing}`)}
              </span>
            </div>
            <Table rows={d.profiles.map((p) => ({ id: p.name, profile: p.name, chain: p.chain.join(" → ") }))} cols={["profile", "chain"]} />
            <div className="border-t">
              <Table rows={d.budgets.slice(0, 20).map((b, i) => ({ ...b, id: String(i) }))} cols={["workload", "scope", "period", "used"]} empty={t("ai.usage.none")} />
            </div>
          </>
        )}
      </Query>
    </Panel>
  );
}

function State({ children }: { children: (d: FlagState) => ReactNode }) {
  const q = useOps<FlagState>("identity", "ai/state", { every: 60_000 });
  return <Query q={q}>{children}</Query>;
}

export default function AIPage() {
  const { t } = useT();
  const { can } = usePerms();
  return (
    <>
      <PageHeader title={t("p.ai")} sub={t("p.ai.d")} />
      <Need any={["ai.usage.read"]}>
        <Tabs
          tabs={[
            { id: "switches", label: t("tab.switches"), content: () => <State>{(d) => <Switches d={d} />}</State> },
            { id: "budgets", label: t("ai.budgets"), content: () => <State>{(d) => <Budgets d={d} />}</State> },
            { id: "scopes", label: t("ai.scopes"), content: () => <State>{(d) => <Scopes d={d} />}</State> },
            {
              id: "policy",
              label: t("ai.policy"),
              content: () => (
                <State>
                  {(d) => (
                    <Panel>
                      <p className="border-b px-4 py-3 text-[13px] text-muted">{t("ai.policy.d")}</p>
                      <FlagTable state={d} keys={["ai.policy.routing"]} actions={(key, value) => <Action name="ai.policy" vars={{ key, value }} />} />
                    </Panel>
                  )}
                </State>
              ),
            },
            { id: "usage", label: t("ai.usage"), content: () => <div className="grid gap-x-4 xl:grid-cols-2">{AI_SERVICES.map((s) => <Usage key={s} service={s} />)}</div> },
            {
              id: "lens",
              label: t("ai.lens_audit"),
              show: can("ai.lens_audit.read"),
              content: () => (
                <List
                  service="lens"
                  path="lens-audit"
                  requireFilter="channel_id"
                  filters={[{ name: "channel_id", placeholder: "uuid" }]}
                  cols={["at", "actor_type", "actor_id", "action", "target_type", "target_id", "reason", "details"]}
                />
              ),
            },
          ]}
        />
      </Need>
    </>
  );
}
