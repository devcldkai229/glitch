"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Pin, PinOff } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { UserAvatar } from "@/components/common/user-avatar";
import { Button } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { useFormat, useT } from "@/i18n/provider";
import { messagingErrorText } from "@/lib/messaging/errors";
import { messagingApi } from "@/lib/messaging/live-client";
import { messagingQueryKeys } from "@/lib/messaging/query-keys";
import type { ProfilesWire } from "@/lib/messaging/wire";

/** Pins of a DM (both participants may pin); kept fresh by message.pinned events. */
export function useDMPins(channelId: string) {
  return useQuery({
    queryKey: messagingQueryKeys.pins(channelId),
    queryFn: () => messagingApi.pins(channelId),
    staleTime: 60_000,
  });
}

export function DMPinsButton({
  channelId,
  profiles,
  onJump,
}: {
  channelId: string;
  profiles: ProfilesWire;
  onJump: (messageId: string) => void;
}) {
  const t = useT();
  const fmt = useFormat();
  const qc = useQueryClient();
  const pins = useDMPins(channelId);
  const [open, setOpen] = useState(false);
  const items = (pins.data?.items ?? []).filter((p) => !p.message.deleted);
  const names = { ...profiles, ...(pins.data?.profiles ?? {}) };

  async function unpin(messageId: string) {
    try {
      await messagingApi.pin(channelId, messageId, false);
    } catch (err) {
      toast.error(messagingErrorText(err));
    } finally {
      void qc.invalidateQueries({ queryKey: messagingQueryKeys.pins(channelId) });
      void qc.invalidateQueries({ queryKey: messagingQueryKeys.history(channelId) });
    }
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            className="relative"
            aria-label={t("social.pins")}
            title={t("social.pins")}
          />
        }
      >
        <Pin />
        {items.length > 0 ? (
          <span className="absolute -top-0.5 -right-0.5 grid min-w-4 place-items-center rounded-full bg-glitch-accent px-1 text-[9px] leading-4 font-bold text-glitch-bg">
            {items.length}
          </span>
        ) : null}
      </PopoverTrigger>
      <PopoverContent align="end" sideOffset={8} className="w-[min(92vw,380px)] p-0">
        <div className="border-b border-glitch-border/60 px-4 py-3">
          <p className="font-display text-sm font-semibold text-glitch-text">{t("social.pins")}</p>
        </div>
        <ul className="max-h-96 overflow-y-auto p-2">
          {pins.isPending ? (
            <li className="px-3 py-6 text-center text-sm text-glitch-muted">{t("social.loadingMessages")}</li>
          ) : items.length === 0 ? (
            <li className="px-3 py-8 text-center">
              <Pin className="mx-auto size-6 text-glitch-muted" aria-hidden />
              <p className="mt-2 text-sm text-glitch-muted">{t("social.noPins")}</p>
            </li>
          ) : (
            items.map((p) => {
              const author = names[p.message.author_id ?? ""];
              return (
                <li key={p.message.id} className="group rounded-lg p-2 hover:bg-glitch-surface-2/70">
                  <div className="flex items-start gap-2.5">
                    <UserAvatar name={author?.displayName ?? "…"} dicebearSeed={author?.avatarSeed} size="sm" />
                    <div className="min-w-0 flex-1">
                      <p className="text-[13px]">
                        <span className="font-semibold text-glitch-text">{author?.displayName ?? "…"}</span>{" "}
                        <span className="text-[11px] text-glitch-muted">{fmt.dateTime(p.message.created_at)}</span>
                      </p>
                      <p className="mt-0.5 line-clamp-3 text-[13px] text-glitch-text/90 [overflow-wrap:anywhere]">
                        {p.message.body || (p.message.sticker ? t("social.stickerPreview", { name: p.message.sticker.name }) : t("social.attachmentPreview"))}
                      </p>
                      <div className="mt-1.5 flex gap-1.5">
                        <Button
                          type="button"
                          size="xs"
                          variant="outline"
                          onClick={() => {
                            setOpen(false);
                            onJump(p.message.id);
                          }}
                        >
                          {t("social.jumpTo")}
                        </Button>
                        <Button type="button" size="xs" variant="ghost" className="gap-1 text-glitch-muted" onClick={() => void unpin(p.message.id)}>
                          <PinOff className="size-3" aria-hidden />
                          {t("social.unpin")}
                        </Button>
                      </div>
                    </div>
                  </div>
                </li>
              );
            })
          )}
        </ul>
      </PopoverContent>
    </Popover>
  );
}
