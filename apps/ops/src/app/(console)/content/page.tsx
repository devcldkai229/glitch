"use client";

import { Action } from "@/components/action";
import { List } from "@/components/list";
import { Need, PageHeader } from "@/components/ui";
import { useT } from "@/i18n";

export default function Content() {
  const { t } = useT();
  return (
    <>
      <PageHeader title={t("p.content")} sub={t("p.content.d")} />
      <Need any={["publishing.glint.read"]}>
        <List
          service="publishing"
          path="glints"
          filters={[{ name: "state", options: ["PUBLISHED", "REVIEW_PENDING", "FAILED_PROCESSING", "REMOVED"] }, { name: "author", placeholder: "uuid" }, { name: "community", placeholder: "uuid" }]}
          cols={[{ f: "id", href: (r) => `/content/${r.id}` }, "format", "title", "caption", "author_user_id", "state", "reaction_count", "comment_count", "published_at"]}
          actions={(r) => (r.state === "REMOVED" ? null : <Action name="glint.takedown" vars={{ id: r.id }} />)}
        />
      </Need>
    </>
  );
}
