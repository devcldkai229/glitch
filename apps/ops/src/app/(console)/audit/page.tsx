"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";

import { Action } from "@/components/action";
import { List } from "@/components/list";
import { Need, PageHeader } from "@/components/ui";
import { useT } from "@/i18n";
import { AUDIT_SERVICES } from "@/lib/actions";
import { usePerms } from "@/lib/session";

/** The audit domains that live in Identity. */
const IDENTITY = ["identity", "governance", "platform", "audit", "case", "ai"];

function Audit() {
  const { t } = useT();
  const { me, can } = usePerms();
  const params = useSearchParams();
  const pathname = usePathname();
  const router = useRouter();
  const all = can("audit.log.read_all");
  const services = AUDIT_SERVICES.filter((s) => all || me.audit_scope.includes(s) || (s === "identity" && me.audit_scope.some((d) => IDENTITY.includes(d))));
  const service = services.find((s) => s === params.get("service")) ?? services[0];
  if (!service) return null;
  return (
    <List
      key={service}
      service={service}
      path="audit"
      title={
        <label className="flex items-center gap-2 font-normal">
          {t("f.service")}
          <select className="field w-auto" value={service} onChange={(e) => router.replace(`${pathname}?service=${e.target.value}`, { scroll: false })}>
            {services.map((s) => (
              <option key={s}>{s}</option>
            ))}
          </select>
        </label>
      }
      filters={[{ name: "outcome", options: ["any", "SUCCEEDED", "DENIED", "FAILED"] }, { name: "actor", placeholder: "uuid" }, { name: "target", placeholder: "id" }, { name: "action", placeholder: "identity.user.suspend" }]}
      cols={["at", "actor_type", "actor_id", "action", "target_type", "target_id", "outcome", "reason_code", "reason_note", "denied_reason", "case_id", "approval_id", "details"]}
    />
  );
}

export default function AuditPage() {
  const { t } = useT();
  return (
    <>
      <PageHeader title={t("p.audit")} sub={t("p.audit.d")}>
        <Action name="audit.export" vars={{}} />
      </PageHeader>
      <Need any={["audit.log.read_all", "audit.log.read_own"]}>
        <Audit />
      </Need>
    </>
  );
}
