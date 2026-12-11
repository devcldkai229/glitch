"use client";

import { List } from "@/components/list";
import { Need, PageHeader } from "@/components/ui";
import { useT } from "@/i18n";

export default function Users() {
  const { t } = useT();
  return (
    <>
      <PageHeader title={t("p.users")} sub={t("p.users.d")} />
      <Need any={["identity.user.read"]}>
        <List
          service="identity"
          path="users"
          requireFilter="q"
          filters={[{ name: "q", placeholder: t("users.q") }]}
          cols={[{ f: "handle", href: (r) => `/users/${r.id}` }, "display_name", "email_masked", "status", "created_at", "last_seen_at"]}
        />
      </Need>
    </>
  );
}
