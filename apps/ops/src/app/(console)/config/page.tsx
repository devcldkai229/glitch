"use client";

import { Action } from "@/components/action";
import { FlagTable, type FlagState } from "@/components/flags";
import { Need, PageHeader, Panel, Query } from "@/components/ui";
import { useT } from "@/i18n";
import { useOps } from "@/lib/api";

function Config() {
  const { t } = useT();
  const q = useOps<FlagState>("identity", "config");
  return (
    <Panel>
      <Query q={q}>
        {(d) => (
          <FlagTable
            state={d}
            keys={d.flags.map((f) => f.key)}
            actions={(key, value) => <Action name="config.set" vars={{ key, value: !value }} subject={t("config.to", { key: t(`k.${key}`), value: t(value ? "off" : "on") })} />}
          />
        )}
      </Query>
    </Panel>
  );
}

export default function ConfigPage() {
  const { t } = useT();
  return (
    <>
      <PageHeader title={t("p.config")} sub={t("p.config.d")} />
      <Need any={["platform.config.read"]}>
        <Config />
      </Need>
    </>
  );
}
