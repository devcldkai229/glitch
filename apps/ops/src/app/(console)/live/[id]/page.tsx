"use client";

import { useParams } from "next/navigation";

import { Action } from "@/components/action";
import { Badge, Details, Id, PageHeader, Panel, Query, Table } from "@/components/ui";
import { useT } from "@/i18n";
import { useOps, type Row } from "@/lib/api";

type Broadcast = Row & { id: string; title: string | null; state: string; host_user_id: string; ended_at: string | null };

export default function LivePage() {
  const { t } = useT();
  const { id } = useParams<{ id: string }>();
  const q = useOps<{ broadcast: Broadcast; moderation: Row[] }>("broadcast", `broadcasts/${id}`, { every: 30_000 });
  return (
    <Query q={q}>
      {({ broadcast: b, moderation }) => (
        <>
          <PageHeader title={b.title || t("untitled")} badge={<Badge value={b.state} />} sub={<Id value={b.id} />}>
            {!b.ended_at && <Action name="live.terminate" vars={{ id: b.id }} subject={b.title ?? ""} />}
            <Action name="user.suspend" vars={{ id: b.host_user_id }} />
            <Action name="case.new" vars={{ target_type: "broadcast", target_id: b.id, kind: "SAFETY" }} />
          </PageHeader>
          <Panel>
            <Details row={b} fields={["host_user_id", "community_id", "topic_key", "audience", "chat_mode", "gifts_enabled", "peak_viewers", "synthetic", "started_at", "live_at", "ended_at", "end_reason"]} />
          </Panel>
          <Panel title={t("moderation")}>
            <Table rows={moderation} cols={["created_at", "action", "actor_user_id", "target_user_id", "reason"]} />
          </Panel>
        </>
      )}
    </Query>
  );
}
