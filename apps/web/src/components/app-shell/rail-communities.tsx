"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { CommunityIcon } from "@/components/common/user-avatar";
import { Skeleton } from "@/components/ui/skeleton";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useShell as useShellAggregate } from "@/hooks/bff/use-shell";
import type { ShellCommunity } from "@/lib/bff/shell-shape";
import { useFormat, useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";

function MentionBadge({ count }: { count: number }) {
  if (count <= 0) return null;
  return (
    <span
      aria-hidden
      className="absolute -right-1 -bottom-1 grid h-5 min-w-5 place-items-center rounded-full bg-glitch-unread px-1 text-[10px] font-bold text-white ring-[3px] ring-glitch-bg"
    >
      {count > 99 ? "99+" : count}
    </span>
  );
}

function RailCommunity({ c, active }: { c: ShellCommunity; active: boolean }) {
  const t = useT();
  const fmt = useFormat();
  const label = c.mentions > 0 ? t("nav.mentions", { name: c.name, count: c.mentions }) : c.name;
  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <Link
            href={`/app/communities/${encodeURIComponent(c.slug || c.id)}`}
            aria-label={label}
            aria-current={active ? "page" : undefined}
            className="group relative flex items-center outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent rounded-2xl"
          />
        }
      >
        <span
          aria-hidden
          className={cn(
            "absolute -left-3 w-1 rounded-r-full bg-glitch-text transition-all duration-200",
            active ? "h-8" : c.mentions > 0 ? "h-2" : "h-0 group-hover:h-4",
          )}
        />
        <CommunityIcon name={c.name} size="md" active={active} className="size-11" />
        <MentionBadge count={c.mentions} />
      </TooltipTrigger>
      <TooltipContent side="right">
        <span className="font-medium">{c.name}</span>
        <span className="ml-2 text-glitch-muted">{t("nav.membersCount", { count: c.memberCount, n: fmt.number(c.memberCount) })}</span>
      </TooltipContent>
    </Tooltip>
  );
}

/**
 * The member's communities on the rail, from the shell aggregate (one request
 * per app load; mention badges update over realtime). While loading, three
 * placeholders keep the rail from jumping.
 */
export function RailCommunities() {
  const pathname = usePathname();
  const t = useT();
  const shell = useShellAggregate();
  const list = shell.data?.communities;

  if (shell.isPending) {
    return (
      <div className="mt-3 flex flex-col items-center gap-2 border-t border-glitch-border/60 pt-3" aria-busy="true">
        {[0, 1, 2].map((i) => (
          <Skeleton key={i} className="size-11 rounded-[1.4rem]" />
        ))}
      </div>
    );
  }
  if (!list || list.length === 0) return null;
  return (
    <div className="mt-3 flex flex-col items-center gap-2 border-t border-glitch-border/60 pt-3" aria-label={t("nav.yourCommunities")}>
      {list.map((c) => {
        const base = `/app/communities/${encodeURIComponent(c.slug || c.id)}`;
        const active = pathname === base || pathname.startsWith(base + "/");
        return <RailCommunity key={c.id} c={c} active={active} />;
      })}
    </div>
  );
}
