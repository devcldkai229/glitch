"use client";

import { Plus, Search, Users, X } from "lucide-react";
import Link from "next/link";
import { useParams, usePathname } from "next/navigation";
import { useAppSession } from "@/hooks/use-app-session";
import { useMemo, useState, type ReactNode } from "react";

import { AppShell } from "@/components/app-shell/app-shell";
import { UserAvatar } from "@/components/common/user-avatar";
import { NewDMDialog } from "@/components/social/new-dm-dialog";
import { Skeleton } from "@/components/ui/skeleton";
import { useDMInbox, useFriendSummary } from "@/hooks/social/use-social";
import { usePresence } from "@/hooks/use-presence";
import { useT } from "@/i18n/provider";
import { relativeTime } from "@/lib/notification/live";
import { socialApi, socialKeys } from "@/lib/social/client";
import { badgeLabel, matchesQuery, type DMProfileWire, type DMWire } from "@/lib/social/types";
import { cn } from "@/lib/utils";
import { useQueryClient } from "@tanstack/react-query";

/**
 * Messages area (GL-ADR-031): the inbox on the left stays mounted while the
 * right side switches between Friends and a conversation, so moving between
 * DMs never refetches the list. On phones the list is the root page and a
 * conversation takes the whole screen.
 */
export function MessagesLayout({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const isRoot = pathname === "/app/messages";
  return (
    <AppShell title="social.title">
      <div className="flex min-h-0 flex-1">
        <aside
          className={cn(
            "min-h-0 w-full shrink-0 flex-col border-r border-glitch-border/70 bg-glitch-surface/30 md:flex md:w-72 lg:w-80",
            isRoot ? "flex" : "hidden",
          )}
        >
          <InboxSidebar />
        </aside>
        <main className={cn("min-h-0 min-w-0 flex-1 flex-col bg-glitch-bg md:flex", isRoot ? "hidden" : "flex")}>
          {children}
        </main>
      </div>
    </AppShell>
  );
}

function InboxSidebar() {
  const t = useT();
  const pathname = usePathname();
  const params = useParams<{ dmId?: string }>();
  const inbox = useDMInbox();
  const summary = useFriendSummary();
  const [q, setQ] = useState("");
  const [picking, setPicking] = useState(false);
  const { data: session } = useAppSession();
  const me = session?.userId;

  const { items, profiles } = useMemo(() => {
    const items: DMWire[] = [];
    const profiles: Record<string, DMProfileWire> = {};
    for (const p of inbox.data?.pages ?? []) {
      items.push(...p.items);
      Object.assign(profiles, p.profiles ?? {});
    }
    return { items, profiles };
  }, [inbox.data]);
  const presence = usePresence(items.slice(0, 100).map((d) => d.peer_user_id));
  const visible = items.filter((d) => {
    const p = profiles[d.peer_user_id];
    return matchesQuery(p?.displayName ?? "", p?.handle ?? "", q);
  });
  const friendsActive = pathname === "/app/messages" || pathname === "/app/messages/friends";
  const incoming = summary.data?.incoming ?? 0;

  return (
    <section className="flex min-h-0 flex-1 flex-col" aria-label={t("social.directMessages")}>
      <div className="border-b border-glitch-border/60 p-3">
        <label className="relative block">
          <span className="sr-only">{t("social.findConversation")}</span>
          <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-glitch-muted" aria-hidden />
          <input
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder={t("social.findConversation")}
            className="h-9 w-full rounded-lg border border-glitch-border/70 bg-glitch-bg pr-2 pl-8 text-sm text-glitch-text outline-none placeholder:text-glitch-muted focus-visible:border-glitch-accent/60 focus-visible:ring-2 focus-visible:ring-glitch-accent/25"
          />
        </label>
      </div>

      <nav className="min-h-0 flex-1 overflow-y-auto px-2 py-2 [scrollbar-width:thin]">
        <Link
          href="/app/messages/friends"
          className={cn(
            "flex h-11 items-center gap-3 rounded-lg px-3 text-sm font-medium outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
            friendsActive ? "bg-glitch-surface text-glitch-text" : "text-glitch-muted hover:bg-glitch-surface/70 hover:text-glitch-text",
          )}
          aria-current={friendsActive ? "page" : undefined}
        >
          <Users className="size-5 shrink-0" aria-hidden />
          <span className="flex-1">{t("social.friends")}</span>
          {incoming > 0 ? (
            <span
              className="min-w-5 rounded-full bg-glitch-danger px-1.5 text-center text-[11px] leading-5 font-bold text-white"
              aria-label={t("social.requestsBadge", { n: incoming })}
            >
              {badgeLabel(incoming)}
            </span>
          ) : null}
        </Link>

        <div className="mt-4 mb-1 flex items-center justify-between px-3">
          <h2 className="text-[11px] font-bold tracking-wide text-glitch-muted uppercase">{t("social.directMessages")}</h2>
          <button
            type="button"
            onClick={() => setPicking(true)}
            className="grid size-6 place-items-center rounded-md text-glitch-muted outline-none hover:bg-glitch-surface hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent"
            aria-label={t("social.newMessage")}
            title={t("social.newMessage")}
          >
            <Plus className="size-4" aria-hidden />
          </button>
        </div>

        {inbox.isPending ? (
          <ul className="space-y-1 px-1" aria-hidden>
            {Array.from({ length: 6 }, (_, i) => (
              <li key={i} className="flex items-center gap-3 px-2 py-2">
                <Skeleton className="size-9 rounded-full" />
                <div className="flex-1 space-y-1.5">
                  <Skeleton className="h-3 w-2/3" />
                  <Skeleton className="h-3 w-1/2" />
                </div>
              </li>
            ))}
          </ul>
        ) : inbox.isError ? (
          <div className="px-3 py-6 text-center text-sm text-glitch-muted">
            <p>{t("social.loadFailed")}</p>
            <button type="button" className="mt-2 text-glitch-accent hover:underline" onClick={() => void inbox.refetch()}>
              {t("common.retry")}
            </button>
          </div>
        ) : items.length === 0 ? (
          <div className="px-3 py-8 text-center">
            <p className="text-sm font-semibold text-glitch-text">{t("social.noConversations")}</p>
            <p className="mt-1 text-[13px] text-glitch-muted">{t("social.noConversationsBody")}</p>
            <button
              type="button"
              onClick={() => setPicking(true)}
              className="mt-3 rounded-lg bg-glitch-accent px-3 py-1.5 text-sm font-semibold text-glitch-bg hover:bg-glitch-accent/90"
            >
              {t("social.newMessage")}
            </button>
          </div>
        ) : (
          <ul className="space-y-0.5">
            {visible.map((d) => (
              <InboxRow
                key={d.id}
                dm={d}
                profile={profiles[d.peer_user_id]}
                meId={me}
                online={presence[d.peer_user_id]}
                active={params?.dmId === d.id}
              />
            ))}
            {visible.length === 0 ? (
              <li className="px-3 py-4 text-center text-[13px] text-glitch-muted">{t("social.noMatch", { q })}</li>
            ) : null}
            {inbox.hasNextPage ? (
              <li>
                <button
                  type="button"
                  onClick={() => void inbox.fetchNextPage()}
                  disabled={inbox.isFetchingNextPage}
                  className="w-full rounded-lg py-2 text-xs text-glitch-muted hover:bg-glitch-surface hover:text-glitch-text"
                >
                  {t("social.loadOlder")}
                </button>
              </li>
            ) : null}
          </ul>
        )}
      </nav>
      <NewDMDialog open={picking} onOpenChange={setPicking} />
    </section>
  );
}

function previewOf(t: ReturnType<typeof useT>, d: DMWire, meId: string | undefined): string {
  const m = d.last_message;
  if (!m) return "";
  const text = m.deleted
    ? t("social.deletedPreview")
    : m.sticker_name
      ? t("social.stickerPreview", { name: m.sticker_name })
      : m.body
        ? m.body
        : m.has_files
          ? t("social.attachmentPreview")
          : "";
  return m.author_id && m.author_id === meId ? `${t("social.you")}: ${text}` : text;
}

function InboxRow({
  dm,
  profile,
  meId,
  online,
  active,
}: {
  dm: DMWire;
  profile: DMProfileWire | undefined;
  meId: string | undefined;
  online: boolean | undefined;
  active: boolean;
}) {
  const t = useT();
  const qc = useQueryClient();
  const name = profile?.displayName ?? "…";
  const unread = active ? 0 : dm.unread;
  const preview = previewOf(t, dm, meId);

  async function hide(e: React.MouseEvent) {
    e.preventDefault();
    e.stopPropagation();
    // Instant: drop it from the cached inbox; the server keeps it hidden until a new message.
    qc.setQueryData(socialKeys.dms, (data: { pages: { items: DMWire[] }[] } | undefined) =>
      data ? { ...data, pages: data.pages.map((p) => ({ ...p, items: p.items.filter((i) => i.id !== dm.id) })) } : data,
    );
    try {
      await socialApi.hideDM(dm.id);
    } finally {
      void qc.invalidateQueries({ queryKey: socialKeys.dms });
    }
  }

  return (
    <li className="group relative">
      <Link
        href={`/app/messages/${dm.id}`}
        prefetch={false}
        className={cn(
          "flex items-center gap-3 rounded-lg px-2 py-2 outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
          active ? "bg-glitch-surface text-glitch-text" : "hover:bg-glitch-surface/70",
        )}
        aria-current={active ? "page" : undefined}
      >
        <UserAvatar
          name={name}
          dicebearSeed={profile?.avatarSeed}
          size="md"
          status={online === undefined ? undefined : online ? "online" : "offline"}
        />
        <div className="min-w-0 flex-1">
          <div className="flex items-baseline gap-2">
            <span className={cn("min-w-0 flex-1 truncate text-sm", unread > 0 ? "font-bold text-glitch-text" : "font-medium text-glitch-text/90")}>
              {name}
            </span>
            {dm.last_message ? (
              <time className="shrink-0 text-[11px] text-glitch-muted group-hover:invisible" dateTime={dm.last_message.at}>
                {relativeTime(dm.last_message.at)}
              </time>
            ) : null}
          </div>
          <div className="flex items-center gap-2">
            <p className={cn("min-w-0 flex-1 truncate text-[13px]", unread > 0 ? "text-glitch-text" : "text-glitch-muted")}>
              {preview}
            </p>
            {unread > 0 ? (
              <span
                className="min-w-5 shrink-0 rounded-full bg-glitch-accent px-1.5 text-center text-[11px] leading-5 font-bold text-glitch-bg"
                aria-label={t("social.unreadCount", { n: unread })}
              >
                {badgeLabel(unread)}
              </span>
            ) : null}
          </div>
        </div>
      </Link>
      <button
        type="button"
        onClick={(e) => void hide(e)}
        className="absolute top-2 right-2 hidden size-6 place-items-center rounded-md text-glitch-muted hover:bg-glitch-surface-2 hover:text-glitch-text focus-visible:grid focus-visible:ring-2 focus-visible:ring-glitch-accent group-hover:grid"
        aria-label={t("social.hide")}
        title={t("social.hide")}
      >
        <X className="size-3.5" aria-hidden />
      </button>
    </li>
  );
}
