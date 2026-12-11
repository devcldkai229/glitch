"use client";

import { useParams } from "next/navigation";

import { Action } from "@/components/action";
import { Badge, Details, Id, PageHeader, Panel, Query } from "@/components/ui";
import { useOps, type Row } from "@/lib/api";

export default function GlintPage() {
  const { id } = useParams<{ id: string }>();
  const q = useOps<Row>("publishing", `glints/${id}`);
  return (
    <Query q={q}>
      {(g) => (
        <>
          <PageHeader title={String(g.title || "Glint")} badge={<Badge value={String(g.state)} />} sub={<Id value={String(g.id)} />}>
            {g.state !== "REMOVED" && <Action name="glint.takedown" vars={{ id: g.id }} />}
            <Action name="user.suspend" vars={{ id: g.author_user_id }} />
            <Action name="case.new" vars={{ target_type: "glint", target_id: g.id, kind: "CONTENT" }} />
          </PageHeader>
          <Panel>
            <Details row={g} fields={["author_user_id", "community_id", "format", "audience", "moderation_state", "reaction_count", "comment_count", "synthetic", "created_at", "published_at", "removed_at"]} />
            {typeof g.caption === "string" && g.caption && <p className="border-t p-4 text-[13px] whitespace-pre-wrap">{g.caption}</p>}
          </Panel>
        </>
      )}
    </Query>
  );
}
