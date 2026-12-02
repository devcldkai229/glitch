"use client";

import { AccountDeletion } from "@/components/profile/settings/account-deletion";
import { useFormat, useT } from "@/i18n/provider";
import { useProfileStore } from "@/stores/profile-store";

export function AccountPanel() {
  const identity = useProfileStore((s) => s.baseline.identity);
  const t = useT();
  const fmt = useFormat();

  const rows: { label: string; value: string; mono?: boolean }[] = [
    { label: t("profileSettings.account.status"), value: t(`profileSettings.status.${identity.status}`) },
    {
      label: t("profileSettings.account.memberSince"),
      value: identity.id ? fmt.date(identity.createdAt, { month: "long", year: "numeric" }) : "—",
    },
    { label: t("profileSettings.account.visibility"), value: t(`profileSettings.visibility.${identity.visibility}`) },
    { label: t("profileSettings.account.handle"), value: identity.handle ? `@${identity.handle}` : "—", mono: true },
  ];

  return (
    <div className="space-y-8">
      <section className="space-y-3">
        <h2 className="font-display text-base font-semibold text-glitch-text">
          {t("profileSettings.account.overview")}
        </h2>
        <dl className="grid gap-3 text-sm sm:grid-cols-2">
          {rows.map((r) => (
            <div key={r.label} className="rounded-lg border border-glitch-border px-3 py-2">
              <dt className="text-xs text-glitch-muted">{r.label}</dt>
              <dd className={r.mono ? "font-mono text-glitch-text" : "text-glitch-text"}>{r.value}</dd>
            </div>
          ))}
        </dl>
      </section>

      <AccountDeletion />
    </div>
  );
}
