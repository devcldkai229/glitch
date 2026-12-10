"use client";

import { Pin, X } from "lucide-react";
import { useSyncExternalStore } from "react";

import { Button } from "@/components/ui/button";
import type {
  ChannelNode,
  CommunityWorkspaceBundle,
  SampleMessage,
} from "@/data/community/types";
import { memberById } from "@/lib/community/workspace-selectors";
import { formatMessageTime } from "@/lib/community/message-layout";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { useT } from "@/i18n/provider";
import { UserAvatar } from "@/components/common/user-avatar";
import { DecoratedAvatar, Nameplate } from "@/components/cosmetics/decorations";
import { MemberProfilePopover } from "@/components/community/workspace/member-profile-popover";
import { usePresence } from "@/hooks/use-presence";
import { cn } from "@/lib/utils";
import { LensPanel } from "@/components/lens/lens-panel";
import { Sheet, SheetContent, SheetHeader, SheetTitle } from "@/components/ui/sheet";

// Below xl the side panel is hidden; Lens then opens as a bottom sheet so it
// stays reachable on phones and tablets.
const NARROW = "(max-width: 1279px)";
function subscribeNarrow(onChange: () => void) {
  const mq = window.matchMedia(NARROW);
  mq.addEventListener("change", onChange);
  return () => mq.removeEventListener("change", onChange);
}
const readNarrow = () => window.matchMedia(NARROW).matches;
const serverNarrow = () => false;

export function CommunityContextPanel({
  bundle,
  channel,
  pinned,
}: {
  bundle: CommunityWorkspaceBundle;
  channel: ChannelNode;
  pinned: SampleMessage[];
}) {
  const t = useT();
  const online = usePresence(bundle.members.slice(0, 100).map((m) => m.id));
  const mode = useCommunityWorkspaceStore((s) => s.contextPanel);
  const setMode = useCommunityWorkspaceStore((s) => s.setContextPanel);
  const pinMessage = useCommunityWorkspaceStore((s) => s.pinMessage);
  const revealMessage = useCommunityWorkspaceStore((s) => s.revealMessage);
  const can = useMessagingCan();
  const canManage = can("MANAGE_MESSAGES");
  const narrow = useSyncExternalStore(subscribeNarrow, readNarrow, serverNarrow);

  if (!mode) return null;

  if (mode === "lens" && narrow) {
    return (
      <Sheet open onOpenChange={(open) => !open && setMode(null)}>
        <SheetContent side="bottom" className="flex h-[85vh] flex-col border-glitch-border bg-glitch-bg p-0">
          <SheetHeader className="border-b border-glitch-border/70 px-4 py-3">
            <SheetTitle>{t("lens.title")}</SheetTitle>
          </SheetHeader>
          <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
            <LensPanel key={channel.id} channelId={channel.id} />
          </div>
        </SheetContent>
      </Sheet>
    );
  }

  return (
    <aside className="hidden w-[300px] shrink-0 flex-col border-l border-glitch-border/80 bg-glitch-bg motion-safe:animate-in motion-safe:slide-in-from-right-2 motion-safe:duration-200 xl:flex">
      <div className="flex items-center justify-between border-b border-glitch-border/70 px-3 py-3">
        <h2 className="font-display text-sm font-semibold text-glitch-text">
          {mode === "members"
            ? t("workspace.members")
            : mode === "pins"
              ? t("workspace.pinnedMessages")
              : mode === "lens"
                ? t("lens.title")
                : t("workspace.channel")}
        </h2>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-8 w-8 p-0"
          aria-label={t("workspace.closePanel")}
          onClick={() => setMode(null)}
        >
          <X className="size-4" />
        </Button>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-3 py-3 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
        {mode === "members" ? (
          <div className="space-y-5">
            {(
              [
                ["online", bundle.members.filter((m) => online[m.id])],
                ["offline", bundle.members.filter((m) => !online[m.id])],
              ] as const
            ).map(([group, list]) =>
              list.length === 0 ? null : (
                <section key={group}>
                  <h3 className="mb-1.5 px-1 text-[11px] font-semibold tracking-[0.06em] text-glitch-muted uppercase">
                    {t(group === "online" ? "common.online" : "common.offline")} — {list.length}
                  </h3>
                  <ul className="space-y-px">
                    {list.map((m) => (
                      <li key={m.id}>
                        <MemberProfilePopover
                          member={m}
                          online={online[m.id]}
                          trigger={
                            <button
                              type="button"
                              aria-label={t("profileCard.open", { name: m.displayName })}
                              className={cn(
                                "flex w-full cursor-pointer items-center gap-2.5 rounded-lg px-1.5 py-1 text-left outline-none hover:bg-glitch-surface/60 focus-visible:ring-2 focus-visible:ring-glitch-accent",
                                group === "offline" && "opacity-60 hover:opacity-100",
                              )}
                            />
                          }
                        >
                        <Nameplate userId={m.id} className="-mx-1.5 -my-1 flex min-w-0 flex-1 items-center gap-2.5 px-1.5 py-1">
                          <DecoratedAvatar userId={m.id} size={32}>
                            <UserAvatar
                              name={m.displayName}
                              dicebearSeed={m.avatarSeed}
                              size="sm"
                              status={online[m.id] === undefined ? undefined : online[m.id] ? "online" : "offline"}
                            />
                          </DecoratedAvatar>
                          <div className="min-w-0">
                            <p className="truncate text-sm font-medium text-glitch-text">{m.displayName}</p>
                            <p className="truncate text-[11px] text-glitch-muted">
                              {m.roleLabel ? `${m.roleLabel} · ` : ""}@{m.handle}
                            </p>
                          </div>
                        </Nameplate>
                        </MemberProfilePopover>
                      </li>
                    ))}
                  </ul>
                </section>
              ),
            )}
          </div>
        ) : null}

        {mode === "pins" ? (
          <ul className="space-y-3">
            {pinned.length === 0 ? (
              <li className="rounded-xl border border-dashed border-glitch-border/60 bg-glitch-surface/20 px-4 py-8 text-center">
                <Pin
                  className="mx-auto mb-2 size-6 text-glitch-muted"
                  aria-hidden
                />
                <p className="text-sm font-medium text-glitch-text">{t("workspace.noPins")}</p>
                <p className="mt-1 text-xs text-glitch-muted">
                  {t("workspace.pinsHint")}
                </p>
              </li>
            ) : (
              pinned.map((p) => {
                const author = memberById(bundle, p.authorId);
                const thumb = p.attachments?.find((a) => a.kind === "image");
                const preview =
                  p.blocks?.find((b) => b.type === "heading")?.text ?? p.body;
                return (
                  <li
                    key={p.id}
                    className="rounded-xl border border-glitch-border/60 bg-glitch-surface/30 p-3"
                  >
                    <div className="flex items-start gap-2.5">
                      {thumb && thumb.kind === "image" ? (
                        // eslint-disable-next-line @next/next/no-img-element
                        <img
                          src={thumb.src}
                          alt=""
                          className="size-12 shrink-0 rounded-md object-cover ring-1 ring-glitch-border/50"
                        />
                      ) : (
                        <span className="flex size-9 shrink-0 items-center justify-center rounded-full bg-glitch-surface text-[11px] font-semibold">
                          {author?.lettermark ?? "?"}
                        </span>
                      )}
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-1.5 text-[11px] text-glitch-muted">
                          <Pin
                            className="size-3 text-glitch-accent"
                            aria-hidden
                          />
                          <span className="font-medium text-glitch-text">
                            {author?.displayName ?? t("workspace.member")}
                          </span>
                          <span>·</span>
                          <time dateTime={p.createdAt}>
                            {formatMessageTime(p.createdAt)}
                          </time>
                        </div>
                        <p className="mt-1 line-clamp-4 text-sm text-glitch-text/90">
                          {preview}
                        </p>
                      </div>
                    </div>
                    <div className="mt-2.5 flex flex-wrap gap-1">
                      <Button
                        type="button"
                        size="sm"
                        variant="outline"
                        className="h-7 text-[10px]"
                        onClick={() => void revealMessage(bundle.communityId, p.channelId, p.id, p.seq)}
                      >{t("workspace.jumpTo")}</Button>
                      {canManage ? (
                        <Button
                          type="button"
                          size="sm"
                          variant="ghost"
                          className="h-7 text-[10px] text-glitch-muted"
                          onClick={() =>
                            pinMessage(bundle.communityId, p.id, false)
                          }
                        >{t("workspace.unpin")}</Button>
                      ) : null}
                    </div>
                  </li>
                );
              })
            )}
          </ul>
        ) : null}

        {mode === "lens" ? <LensPanel key={channel.id} channelId={channel.id} /> : null}

        {mode === "channel" ? (
          <dl className="space-y-3 text-sm">
            <div>
              <dt className="text-[11px] uppercase text-glitch-muted">{t("workspace.infoName")}</dt>
              <dd className="text-glitch-text">#{channel.name}</dd>
            </div>
            <div>
              <dt className="text-[11px] uppercase text-glitch-muted">{t("workspace.infoTopic")}</dt>
              <dd className="text-glitch-text">
                {channel.topic || t("workspace.noTopic")}
              </dd>
            </div>
            <div>
              <dt className="text-[11px] uppercase text-glitch-muted">{t("workspace.infoType")}</dt>
              <dd className="text-glitch-text">{t(`manage.types.${channel.channelType}`)}</dd>
            </div>
            {channel.slowmodeSeconds > 0 ? (
              <div>
                <dt className="text-[11px] uppercase text-glitch-muted">{t("workspace.slowmode")}</dt>
                <dd className="text-glitch-text">
                  {t("workspace.slowmodeValue", { seconds: channel.slowmodeSeconds })}
                </dd>
              </div>
            ) : null}
            <p className="text-[10px] text-glitch-muted">{t("workspace.threadsHint")}</p>
          </dl>
        ) : null}
      </div>
    </aside>
  );
}
