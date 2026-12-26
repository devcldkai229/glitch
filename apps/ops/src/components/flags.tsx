"use client";

import type { ReactNode } from "react";

import { Badge, Table } from "./ui";
import { useT } from "@/i18n";

export type FlagState = {
  flags: { key: string; kind: "bool" | "int" | "choice"; default: unknown; owner: string }[];
  overrides: { key: string; scope_type: string; scope_id: string; value: unknown; updated_at: string; updated_by_name: string }[];
};

const globalOf = (s: FlagState, key: string) => s.overrides.find((o) => o.key === key && o.scope_type === "global");

/** What a flag is now, for everyone. */
export const valueOf = (s: FlagState, key: string) => globalOf(s, key)?.value ?? s.flags.find((f) => f.key === key)?.default;

export function FlagTable({ state, keys, actions }: { state: FlagState; keys: string[]; actions: (key: string, value: unknown) => ReactNode }) {
  const { t, has } = useT();
  const rows = keys.map((key) => {
    const o = globalOf(state, key);
    return { id: key, key, now: valueOf(state, key), owner: state.flags.find((f) => f.key === key)?.owner, updated_at: o?.updated_at, updated_by_name: o?.updated_by_name };
  });
  return (
    <Table
      rows={rows}
      cols={[
        { f: "key", render: (r) => <span title={String(r.key)}>{has(`k.${r.key}`) ? t(`k.${r.key}`) : String(r.key)}</span> },
        { f: "now", render: (r) => (typeof r.now === "boolean" ? <Badge value={r.now ? "ON" : "OFF"} /> : has(`s.${r.now}`) ? t(`s.${r.now}`) : String(r.now)) },
        "owner",
        "updated_by_name",
        "updated_at",
      ]}
      actions={(r) => actions(String(r.key), r.now)}
    />
  );
}
