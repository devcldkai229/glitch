"use client";

import Link from "next/link";
import { useParams, usePathname } from "next/navigation";
import type { ReactNode } from "react";
import { Lock } from "lucide-react";

import { EmptyState } from "@/components/common/states";
import { SETTINGS_SECTIONS } from "@/components/community/people/settings-hub";
import { buttonVariants } from "@/components/ui/button";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { useT } from "@/i18n/provider";

/**
 * Settings sections opened by URL: when the caller's bits are known and none
 * opens the section, show "no access" instead of letting each panel fail on
 * the API's 404. UX only — Community still checks every call.
 */
export function SettingsSectionGate({ children }: { children: ReactNode }) {
  const t = useT();
  const { liveBits, can } = useLiveCommunityGate();
  const pathname = usePathname();
  const { idOrSlug } = useParams<{ idOrSlug: string }>();
  const section = pathname.split("/settings/")[1]?.split("/")[0];
  const rule = SETTINGS_SECTIONS.find((s) => s.href === section);
  if (!rule || liveBits == null || rule.anyOf.some((bit) => can(bit))) return <>{children}</>;
  return (
    <div className="mx-auto max-w-2xl px-4 py-16 sm:px-6" data-testid="settings-no-access">
      <EmptyState
        icon={Lock}
        title={t("communitySettings.noAccessTitle")}
        description={t("communitySettings.noAccessBody")}
        action={
          <Link href={`/app/communities/${idOrSlug}/settings`} className={buttonVariants({ variant: "outline", size: "sm" })}>
            {t("communitySettings.backToSettings")}
          </Link>
        }
      />
    </div>
  );
}
