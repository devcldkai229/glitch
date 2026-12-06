"use client";

import { useMemo, useState } from "react";
import { Search, Users } from "lucide-react";

import { MemberDetailSheet } from "@/components/community/people/member-detail-sheet";
import { StatusBadge } from "@/components/community/status-badge";
import { Input } from "@/components/ui/input";
import type { CommunityWorld, MemberRecord } from "@/data/community/types";
import { usePresence } from "@/hooks/use-presence";
import { useFormat, useT } from "@/i18n/provider";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { cn } from "@/lib/utils";
import { useCommunityPeopleStore } from "@/stores/community-people-store";

export function MemberDirectory({ community }: { community: CommunityWorld }) {
  const ensureBundle = useCommunityPeopleStore((s) => s.ensureBundle);
  const bundle = ensureBundle(community.id);
  const [q, setQ] = useState("");
  const [roleFilter, setRoleFilter] = useState<string>("all");
  const [selected, setSelected] = useState<MemberRecord | null>(null);
  const t = useT();
  const fmt = useFormat();

  const members = useMemo(() => {
    const query = q.trim().toLowerCase();
    return bundle.members
      .filter((m) => m.status === "ACTIVE" || m.status === "BANNED")
      .filter((m) => {
        if (roleFilter !== "all" && !m.roleIds.includes(roleFilter)) return false;
        if (!query) return true;
        return (
          m.displayName.toLowerCase().includes(query) ||
          m.handle.toLowerCase().includes(query) ||
          (m.nickname?.toLowerCase().includes(query) ?? false)
        );
      })
      .sort((a, b) => a.joinedAt.localeCompare(b.joinedAt));
  }, [bundle.members, q, roleFilter]);
  const online = usePresence(isCommunityLive() ? members.slice(0, 100).map((m) => m.id) : []);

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

      <div className="mb-4 flex flex-col gap-2 sm:flex-row sm:items-center">
        <div className="relative min-w-0 flex-1">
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
        <select
          className="h-8 rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm text-glitch-text"
          value={roleFilter}
          onChange={(e) => setRoleFilter(e.target.value)}
          aria-label={t("members.filterByRole")}
        >
          <option value="all">{t("members.allRoles")}</option>
          {bundle.roles.map((r) => (
            <option key={r.id} value={r.id}>
              {r.name}
            </option>
          ))}
        </select>
      </div>

      <ul className="divide-y divide-glitch-border/60 rounded-xl border border-glitch-border/70">
        {members.map((m) => {
          const roles = bundle.roles.filter((r) => m.roleIds.includes(r.id));
          return (
            <li key={m.id}>
              <button
                type="button"
                className="flex w-full items-center gap-3 px-3 py-3 text-left hover:bg-glitch-surface/40 focus-visible:ring-2 focus-visible:ring-glitch-accent"
                onClick={() => setSelected(m)}
              >
                <span className="relative flex size-9 shrink-0 items-center justify-center rounded-full bg-glitch-surface font-display text-xs font-semibold">
                  {m.lettermark}
                  {online[m.id] !== undefined ? (
                    <span
                      className={cn(
                        "absolute -right-0.5 -bottom-0.5 size-3 rounded-full ring-2 ring-glitch-bg",
                        online[m.id] ? "bg-emerald-500" : "bg-glitch-muted/60",
                      )}
                      title={online[m.id] ? t("common.online") : t("common.offline")}
                      aria-label={online[m.id] ? t("common.online") : t("common.offline")}
                    />
                  ) : null}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="flex flex-wrap items-center gap-2">
                    <span className="font-medium text-glitch-text">
                      {m.nickname || m.displayName}
                    </span>
                    {m.isOwner ? <StatusBadge tone="accent">{t("members.owner")}</StatusBadge> : null}
                    {m.status === "BANNED" ? (
                      <StatusBadge tone="danger">{t("members.banned")}</StatusBadge>
                    ) : null}
                    {m.mutedUntil && m.mutedUntil > new Date().toISOString() ? (
                      <StatusBadge tone="warn">{t("members.timedOut")}</StatusBadge>
                    ) : null}
                  </span>
                  <span className="block truncate text-xs text-glitch-muted">
                    @{m.handle}
                    {m.nickname ? ` · ${m.displayName}` : ""} · {t("members.joined", { date: fmt.date(m.joinedAt) })}
                  </span>
                </span>
                <span className="hidden flex-wrap justify-end gap-1 sm:flex">
                  {roles
                    .filter((r) => !r.isDefault)
                    .slice(0, 2)
                    .map((r) => (
                      <span
                        key={r.id}
                        className="rounded-full px-2 py-0.5 text-[10px] text-glitch-bg"
                        style={{ backgroundColor: r.color }}
                      >
                        {r.name}
                      </span>
                    ))}
                </span>
              </button>
            </li>
          );
        })}
        {members.length === 0 ? (
          <li className="px-4 py-10 text-center text-sm text-glitch-muted">
            {t("members.empty")}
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
