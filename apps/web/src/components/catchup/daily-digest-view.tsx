"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { CalendarDays, ChevronLeft, ChevronRight, Sparkles } from "lucide-react";
import { useMemo } from "react";

import { CatchupDigest } from "@/components/catchup/catchup-digest";
import { CatchupSettingsCard } from "@/components/catchup/catchup-settings-card";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/common/states";
import { Button } from "@/components/ui/button";
import { useWorkspaceHydrate } from "@/hooks/use-workspace-hydrate";
import { useFormat, useT } from "@/i18n/provider";
import { dailyDigest, getCatchupSettings, type CatchupDigestWire } from "@/lib/catchup/api";
import { shiftDate, todayIn, validDate } from "@/lib/catchup/schedule";

function CommunityDigest({ digest }: { digest: CatchupDigestWire }) {
  const t = useT();
  // Channel names and the community's slug come from the workspace it opens (cached).
  const hydrate = useWorkspaceHydrate(digest.community_id, true);
  const nav = hydrate.data?.nav;
  const channelNames = useMemo(
    () => Object.fromEntries((hydrate.data?.channels ?? []).map((c) => [c.id, c.name])),
    [hydrate.data?.channels],
  );
  const slug = nav?.slug ?? digest.community_id;
  return (
    <article className="space-y-4 rounded-2xl bg-glitch-surface/40 p-4 ring-1 ring-glitch-border/60 sm:p-5">
      <header className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="font-display text-lg font-semibold text-glitch-text">{nav?.name ?? t("notif.aCommunity")}</h2>
        <Link href={`/app/communities/${encodeURIComponent(slug)}/catchup`} className="text-xs font-medium text-glitch-accent hover:underline">
          {t("catchup.openLatest")}
        </Link>
      </header>
      <CatchupDigest digest={digest} slug={slug} channelNames={channelNames} />
    </article>
  );
}

/** Daily digest page (AI-5): one digest per community, a day picker and the settings. */
export function DailyDigestView() {
  const t = useT();
  const fmt = useFormat();
  const router = useRouter();
  const params = useSearchParams();
  const settings = useQuery({ queryKey: ["catchup", "settings"], queryFn: getCatchupSettings, staleTime: 60_000 });
  const today = todayIn(settings.data?.timezone ?? "Asia/Ho_Chi_Minh");
  const date = validDate(params.get("date")) ?? today;
  const q = useQuery({ queryKey: ["catchup", "daily", date], queryFn: () => dailyDigest(date), staleTime: 60_000 });
  const go = (d: string) => router.replace(d === today ? "/app/catchup/daily" : `/app/catchup/daily?date=${d}`);

  return (
    <main className="min-w-0 flex-1 overflow-y-auto">
      <div className="mx-auto max-w-3xl space-y-6 px-4 py-6 sm:px-6">
        <header className="space-y-1">
          <h1 className="flex items-center gap-2 font-display text-2xl font-semibold text-glitch-text">
            <CalendarDays className="size-6 text-glitch-accent" aria-hidden />
            {t("catchup.dailyTitle")}
          </h1>
          <p className="text-sm text-glitch-muted">{t("catchup.dailySub")}</p>
        </header>

        <CatchupSettingsCard />

        <nav aria-label={t("catchup.dayPicker")} className="flex items-center justify-between gap-2">
          <Button size="sm" variant="ghost" onClick={() => go(shiftDate(date, -1))} aria-label={t("catchup.prevDay")}>
            <ChevronLeft className="size-4" aria-hidden />
          </Button>
          <p className="text-sm font-medium text-glitch-text capitalize" suppressHydrationWarning>
            {fmt.date(new Date(`${date}T12:00:00Z`), { weekday: "long", day: "numeric", month: "long" })}
          </p>
          <Button size="sm" variant="ghost" disabled={date >= today} onClick={() => go(shiftDate(date, 1))} aria-label={t("catchup.nextDay")}>
            <ChevronRight className="size-4" aria-hidden />
          </Button>
        </nav>

        {q.isPending ? (
          <ListSkeleton rows={4} avatar={false} />
        ) : q.isError ? (
          <ErrorState title={t("catchup.dailyFailed")} description={t("states.errorBody")} onRetry={() => void q.refetch()} />
        ) : q.data.digests.length === 0 ? (
          <EmptyState
            icon={Sparkles}
            title={q.data.state === "PENDING" ? t("catchup.dailyPending") : t("catchup.dailyEmpty")}
            description={settings.data?.daily_enabled ? t("catchup.dailyEmptyOn") : t("catchup.dailyEmptyOff")}
          />
        ) : (
          <div className="space-y-6">
            {q.data.digests.map((d) => (
              <CommunityDigest key={d.digest_id ?? d.community_id} digest={d} />
            ))}
          </div>
        )}
      </div>
    </main>
  );
}
