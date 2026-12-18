"use client";

import { useMemo, useState } from "react";
import { Search, Users } from "lucide-react";

import { UserAvatar } from "@/components/common/user-avatar";
import { ErrorState, ListSkeleton } from "@/components/common/states";
import { MemberDetailSheet } from "@/components/community/people/member-detail-sheet";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";
import { StatusBadge } from "@/components/community/status-badge";
import { Input } from "@/components/ui/input";
import type { MemberRecord } from "@/data/community/types";
import { usePresence } from "@/hooks/use-presence";
import { useWorkspaceMembers } from "@/hooks/use-workspace-members";
import { useFormat, useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";

export function MembersClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  const membersQ = useWorkspaceMembers(idOrSlug, true);
  const [q, setQ] = useState("");
  const [selected, setSelected] = useState<MemberRecord | null>(null);
  const t = useT();
  const fmt = useFormat();

  const members: MemberRecord[] = useMemo(() => {
    if (!community) return [];
    return (membersQ.data?.items ?? []).map((m) => ({
      id: m.id,
      communityId: community.id,
      displayName: m.displayName,
      handle: m.handle,
      nickname: m.nickname,
      lettermark: m.lettermark,
      avatarSeed: m.avatarSeed,
      joinedAt: m.joinedAt,
      status: m.status,
      roleIds: m.roleIds,
      mutedUntil: m.mutedUntil,
      isOwner: m.isOwner,
    }));
  }, [membersQ.data?.items, community]);

  const filtered = useMemo(() => {
    const query = q.trim().toLowerCase();
    if (!query) return members;
    return members.filter(
      (m) =>
        m.displayName.toLowerCase().includes(query) ||
        m.handle.toLowerCase().includes(query) ||
        (m.nickname?.toLowerCase().includes(query) ?? false),
    );
  }, [members, q]);

  const online = usePresence(filtered.slice(0, 100).map((m) => m.id));

  if (!community || membersQ.isLoading) {
    return (
      <div className="mx-auto max-w-4xl px-4 py-6 sm:px-6">
        <ListSkeleton rows={6} />
      </div>
    );
  }

  if (membersQ.isError) {
    return (
      <div className="mx-auto max-w-md px-4 py-10">
        <ErrorState
          title={t("members.loadFailed")}
          description={t("states.errorBody")}
          onRetry={() => void membersQ.refetch()}
        />
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-4xl px-4 py-6 sm:px-6">
      <header className="mb-6">
        <p className="text-xs text-glitch-muted">{community.name}</p>
        <h1 className="mt-1 flex items-center gap-2 font-display text-2xl font-semibold text-glitch-text">
          <Users className="size-6 text-glitch-accent" aria-hidden />
          {t("members.title")}
        </h1>
        <p className="mt-2 text-sm text-glitch-muted">
          {t("members.summary", { count: community.memberCount })}
        </p>
      </header>

      <div className="relative mb-4 min-w-0">
        <Search
          className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-glitch-muted"
          aria-hidden
        />
        <Input
          className="pl-8"
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder={t("members.filter")}
          aria-label={t("members.filter")}
        />
      </div>

      <ul className="divide-y divide-glitch-border/60 rounded-lg border border-glitch-border/80">
        {filtered.map((m) => (
          <li key={m.id}>
            <button
              type="button"
              className="flex w-full items-center gap-3 px-3 py-2.5 text-left text-sm hover:bg-glitch-surface/40"
              onClick={() => setSelected(m)}
            >
              <span className="relative flex shrink-0" aria-hidden>
                <UserAvatar name={m.displayName} dicebearSeed={m.avatarSeed} size="sm" />
                {online[m.id] !== undefined ? (
                  <span
                    className={cn(
                      "absolute -right-0.5 -bottom-0.5 size-2.5 rounded-full ring-2 ring-glitch-bg",
                      online[m.id] ? "bg-emerald-500" : "bg-glitch-muted/60",
                    )}
                  />
                ) : null}
              </span>
              <div className="min-w-0 flex-1">
                <p className="truncate font-medium text-glitch-text">
                  {m.nickname || m.displayName}
                  {m.isOwner ? (
                    <span className="ml-2 text-xs text-glitch-muted">{t("members.owner_tag")}</span>
                  ) : null}
                </p>
                <p className="truncate text-xs text-glitch-muted">
                  @{m.handle} · {t("members.joined", { date: fmt.date(m.joinedAt) })}
                  {online[m.id] ? ` · ${t("common.online")}` : ""}
                </p>
              </div>
              <StatusBadge tone={m.status === "ACTIVE" ? "ok" : "warn"}>
                {t(`members.status.${m.status}`)}
              </StatusBadge>
            </button>
          </li>
        ))}
        {filtered.length === 0 ? (
          <li className="px-3 py-6 text-center text-sm text-glitch-muted">{t("members.empty")}</li>
        ) : null}
      </ul>

      <MemberDetailSheet
        community={community}
        member={selected}
        open={Boolean(selected)}
        onOpenChange={(open) => {
          if (!open) setSelected(null);
        }}
      />
    </div>
  );
}
