"use client";

import { List } from "@/components/list";
import { Need, PageHeader } from "@/components/ui";
import { useT } from "@/i18n";

export default function Communities() {
  const { t } = useT();
  return (
    <>
      <PageHeader title={t("p.communities")} sub={t("p.communities.d")} />
      <Need any={["community.community.read"]}>
        <List
          service="community"
          path="communities"
          filters={[{ name: "q", placeholder: t("communities.q") }, { name: "filter", options: ["any", "held", "delisted", "ai_disabled"] }, { name: "state", options: ["any", "ACTIVE", "ARCHIVED"] }]}
          cols={[{ f: "name", href: (r) => `/communities/${r.id}` }, "slug", "state", "visibility", "member_count", "owner_user_id", "created_at"]}
        />
      </Need>
    </>
  );
}
