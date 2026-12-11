"use client";

import { useParams } from "next/navigation";

import { Action } from "@/components/action";
import { Badge, Details, Id, PageHeader, Panel, Query, Table } from "@/components/ui";
import { useT } from "@/i18n";
import { useOps, type Row } from "@/lib/api";

export default function VoicePage() {
  const { t } = useT();
  const { id } = useParams<{ id: string }>();
  const q = useOps<{ session: Row; participants: Row[] }>("media", `voice-sessions/${id}`, { every: 30_000 });
  return (
    <Query q={q}>
      {({ session: s, participants }) => (
        <>
          <PageHeader title={t("tab.voice")} badge={<Badge value={String(s.state)} />} sub={<Id value={String(s.id)} />}>
            {s.state === "OPEN" && <Action name="voice.disconnect" vars={{ id: s.context_id }} subject={t("voice.all")} />}
          </PageHeader>
          <Panel>
            <Details row={s} fields={["context_type", "context_id", "community_id", "opened_at", "closed_at", "close_reason"]} />
          </Panel>
          <Panel title={t("f.participants")}>
            <Table
              rows={participants}
              cols={["user_id", "state", "can_speak", "self_mute", "server_mute", "joined_at"]}
              actions={(r) => <Action name="voice.disconnect" vars={{ id: s.context_id, user_ids: [r.user_id] }} subject={String(r.user_id).slice(0, 8)} />}
            />
          </Panel>
        </>
      )}
    </Query>
  );
}
