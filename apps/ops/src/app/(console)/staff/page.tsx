"use client";

import { Action } from "@/components/action";
import { List } from "@/components/list";
import { Need, PageHeader } from "@/components/ui";
import { useT } from "@/i18n";
import { ROLES } from "@/lib/actions";

export default function Staff() {
  const { t } = useT();
  return (
    <>
      <PageHeader title={t("p.staff")} sub={t("p.staff.d")}>
        <Action name="staff.invite" vars={{}} />
      </PageHeader>
      <Need any={["identity.staff.read"]}>
        <List
          service="identity"
          path="staff"
          filters={[{ name: "status", options: ["any", "ACTIVE", "INVITED", "SUSPENDED", "DISABLED"] }, { name: "role", options: ["any", ...ROLES] }]}
          cols={[
            { f: "display_name", href: (r) => `/staff/${r.id}` },
            "email_masked",
            "status",
            { f: "roles", render: (r) => (r.roles as { role: string }[]).map((x) => t(`role.${x.role}`)).join(", ") || "—" },
            "mfa",
            "last_login_at",
          ]}
        />
      </Need>
    </>
  );
}
