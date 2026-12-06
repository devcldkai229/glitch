"use client";

import { Pin, X } from "lucide-react";

import { Button } from "@/components/ui/button";
import type {
  ChannelNode,
  CommunityWorkspaceBundle,
  SampleMessage,
} from "@/data/community/types";
import { memberById } from "@/data/community/workspace-fixtures";
import { formatMessageTime } from "@/lib/community/message-layout";
import { hasCapability } from "@/lib/community/permissions";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { isMessagingLive } from "@/lib/messaging/messaging-data-source";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { useT } from "@/i18n/provider";
import { usePresence } from "@/hooks/use-presence";
import { cn } from "@/lib/utils";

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
  const online = usePresence(isMessagingLive() ? bundle.members.slice(0, 100).map((m) => m.id) : []);
  const mode = useCommunityWorkspaceStore((s) => s.contextPanel);
  const setMode = useCommunityWorkspaceStore((s) => s.setContextPanel);
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const pinMessage = useCommunityWorkspaceStore((s) => s.pinMessage);
  const jumpToMessage = useCommunityWorkspaceStore((s) => s.jumpToMessage);
  const can = useMessagingCan();
  const canManage = isMessagingLive() ? can("MANAGE_MESSAGES") : hasCapability(persona, "MANAGE_MESSAGES");

  if (!mode) return null;

  return (
    <aside className="hidden w-[300px] shrink-0 flex-col border-l border-glitch-border/80 bg-glitch-bg motion-safe:animate-in motion-safe:slide-in-from-right-2 motion-safe:duration-200 xl:flex">
      <div className="flex items-center justify-between border-b border-glitch-border/70 px-3 py-3">
        <h2 className="font-display text-sm font-semibold text-glitch-text">
          {mode === "members"
            ? t("workspace.members")
            : mode === "pins"
              ? t("workspace.pinnedMessages")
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
          <ul className="space-y-2">
            {bundle.members.map((m) => (
              <li key={m.id} className="flex items-center gap-2.5">
                <span className="relative flex size-8 items-center justify-center rounded-full bg-glitch-surface text-xs font-semibold text-glitch-text">
                  {m.lettermark}
                  {online[m.id] !== undefined ? (
                    <span
                      className={cn(
                        "absolute bottom-0 right-0 size-2 rounded-full ring-2 ring-glitch-bg",
                        online[m.id] ? "bg-emerald-500" : "bg-glitch-muted/60",
                      )}
                      title={online[m.id] ? t("common.online") : t("common.offline")}
                      aria-label={online[m.id] ? t("common.online") : t("common.offline")}
                    />
                  ) : null}
                </span>
                <div className="min-w-0">
                  <p className="truncate text-sm text-glitch-text">
                    {m.displayName}
                  </p>
                  <p className="truncate text-[11px] text-glitch-muted">
                    {m.roleLabel} · @{m.handle}
                  </p>
                </div>
              </li>
            ))}
            <p className="pt-2 text-[10px] text-glitch-muted">
              Presence is sample data only.
            </p>
          </ul>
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
                  Pin important updates from the message menu. Cap is a product
                  concept — this preview does not enforce a remote limit.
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
                        onClick={() => jumpToMessage(p.id)}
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

        {mode === "channel" ? (
          <dl className="space-y-3 text-sm">
            <div>
              <dt className="text-[11px] uppercase text-glitch-muted">Name</dt>
              <dd className="text-glitch-text">#{channel.name}</dd>
            </div>
            <div>
              <dt className="text-[11px] uppercase text-glitch-muted">Topic</dt>
              <dd className="text-glitch-text">
                {channel.topic || t("workspace.noTopic")}
              </dd>
            </div>
            <div>
              <dt className="text-[11px] uppercase text-glitch-muted">Type</dt>
              <dd className="text-glitch-text">{channel.channelType}</dd>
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
