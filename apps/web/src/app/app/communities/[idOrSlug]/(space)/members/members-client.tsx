"use client";

import { useMemo, useState } from "react";
import { Search, Users } from "lucide-react";

import { MemberDetailSheet } from "@/components/community/people/member-detail-sheet";
import { MemberDirectory } from "@/components/community/people/member-directory";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";
import { StatusBadge } from "@/components/community/status-badge";
import { Input } from "@/components/ui/input";
import type { MemberRecord } from "@/data/community/types";
import { useWorkspaceHydrate } from "@/hooks/use-workspace-hydrate";
import { useWorkspaceMembers } from "@/hooks/use-workspace-members";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { navToCommunityWorld } from "@/lib/community/nav-to-world";

export function MembersClient({ idOrSlug }: { idOrSlug: string }) {
  const live = isCommunityLive();
  const fixtureCommunity = useCommunityFromSlug(idOrSlug);
  const hydrate = useWorkspaceHydrate(idOrSlug, live);
  const membersQ = useWorkspaceMembers(idOrSlug, live);

  if (!live) {
    if (!fixtureCommunity) return null;
    return <MemberDirectory community={fixtureCommunity} />;
  }

  return (
    <LiveMembersDirectory
      idOrSlug={idOrSlug}
      hydrate={hydrate}
      membersQ={membersQ}
    />
  );
}

function LiveMembersDirectory({
  hydrate,
  membersQ,
}: {
  idOrSlug: string;
  hydrate: ReturnType<typeof useWorkspaceHydrate>;
  membersQ: ReturnType<typeof useWorkspaceMembers>;
}) {
  const [q, setQ] = useState("");
  const [selected, setSelected] = useState<MemberRecord | null>(null);

  const community = hydrate.data ? navToCommunityWorld(hydrate.data.nav) : null;

  const members: MemberRecord[] = useMemo(() => {
    if (!community) return [];
    const items = membersQ.data?.items ?? [];
    return items.map((m) => ({
      id: m.id,
      communityId: community.id,
      displayName: m.displayName,
      handle: m.handle,
      nickname: m.nickname,
      lettermark: m.lettermark,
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

  if (hydrate.isLoading || membersQ.isLoading) {
    return (
      <div className="flex min-h-[40vh] items-center justify-center text-sm text-glitch-muted">
        Loading members…
      </div>
    );
  }

  if (hydrate.isError || membersQ.isError || !community) {
    return (
      <div className="mx-auto max-w-md px-4 py-10 text-center text-sm text-glitch-muted">
        {membersQ.error instanceof Error
          ? membersQ.error.message
          : hydrate.error instanceof Error
            ? hydrate.error.message
            : "Could not load members."}
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-4xl px-4 py-6 sm:px-6">
      <header className="mb-6">
        <p className="text-xs text-glitch-muted">{community.name}</p>
        <h1 className="mt-1 flex items-center gap-2 font-display text-2xl font-semibold text-glitch-text">
          <Users className="size-6 text-glitch-accent" aria-hidden />
          Members
        </h1>
        <p className="mt-2 text-sm text-glitch-muted">
          {community.memberCount.toLocaleString()} members · live from Community
          #13 (+ Identity labels when configured).
        </p>
      </header>

      <div className="mb-4">
        <div className="relative min-w-0 flex-1">
          <Search
            className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-glitch-muted"
            aria-hidden
          />
          <Input
            className="pl-8"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Filter members…"
            aria-label="Filter members"
          />
        </div>
      </div>

      <ul className="divide-y divide-glitch-border/60 rounded-lg border border-glitch-border/80">
        {filtered.map((m) => (
          <li key={m.id}>
            <button
              type="button"
              className="flex w-full items-center gap-3 px-3 py-2.5 text-left text-sm hover:bg-glitch-surface/40"
              onClick={() => setSelected(m)}
            >
              <span
                className="flex size-8 shrink-0 items-center justify-center rounded-full bg-glitch-surface text-xs font-semibold text-glitch-text"
                aria-hidden
              >
                {m.lettermark}
              </span>
              <div className="min-w-0 flex-1">
                <p className="truncate font-medium text-glitch-text">
                  {m.nickname || m.displayName}
                  {m.isOwner ? (
                    <span className="ml-2 text-xs text-glitch-muted">owner</span>
                  ) : null}
                </p>
                <p className="truncate text-xs text-glitch-muted">@{m.handle}</p>
              </div>
              <StatusBadge tone="ok">{m.status}</StatusBadge>
            </button>
          </li>
        ))}
        {filtered.length === 0 ? (
          <li className="px-3 py-6 text-center text-sm text-glitch-muted">
            No members match.
          </li>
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
