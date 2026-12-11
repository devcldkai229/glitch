"use client";

import { Action } from "@/components/action";
import { List } from "@/components/list";
import { Need, PageHeader, Tabs } from "@/components/ui";
import { useT } from "@/i18n";

export default function Live() {
  const { t } = useT();
  return (
    <>
      <PageHeader title={t("p.live")} sub={t("p.live.d")} />
      <Need any={["broadcast.live.read"]}>
        <Tabs
          tabs={[
            {
              id: "live",
              label: t("tab.live"),
              content: () => (
                <List
                  service="broadcast"
                  path="broadcasts"
                  every={30_000}
                  filters={[{ name: "state", options: ["ACTIVE", "LIVE", "ENDED", "FAILED"] }]}
                  cols={[{ f: "id", href: (r) => `/live/${r.id}` }, "title", "host_user_id", "state", "audience", "peak_viewers", "live_at"]}
                  actions={(r) => (r.ended_at ? null : <Action name="live.terminate" vars={{ id: r.id }} subject={String(r.title ?? "")} />)}
                />
              ),
            },
            { id: "voice", label: t("tab.voice"), content: () => <List service="media" path="voice-sessions" every={30_000} cols={[{ f: "id", href: (r) => `/voice/${r.id}` }, "context_type", "community_id", "participants", "opened_at"]} /> },
          ]}
        />
      </Need>
    </>
  );
}
