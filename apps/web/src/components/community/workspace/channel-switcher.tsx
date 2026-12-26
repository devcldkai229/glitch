"use client";

import { useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import { Search } from "lucide-react";

import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import type { CommunityWorld } from "@/data/community/types";
import { visibleChannels } from "@/lib/community/channel-tree";
import { canViewChannel } from "@/lib/community/permissions";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { useT } from "@/i18n/provider";

export function ChannelSwitcher({ community }: { community: CommunityWorld }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const router = useRouter();
  const can = useMessagingCan();
  const ensureBundle = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const bundle = ensureBundle(community.id);

  const channels = useMemo(() => {
    const list = visibleChannels(bundle, (ch) =>
      canViewChannel(can, ch),
    ).filter(
      (c) => c.state === "ACTIVE" || c.state === "ARCHIVED",
    );
    const query = q.trim().toLowerCase();
    if (!query) return list;
    return list.filter(
      (c) =>
        c.name.toLowerCase().includes(query) ||
        c.slug.toLowerCase().includes(query) ||
        c.topic.toLowerCase().includes(query),
    );
  }, [bundle, can, q]);

  return (
    <>
      <button
        type="button"
        className="flex h-8 w-full items-center gap-2 rounded-lg bg-glitch-bg/60 px-2.5 text-left text-[13px] text-glitch-muted ring-1 ring-glitch-border/60 transition-colors outline-none hover:text-glitch-text hover:ring-glitch-border focus-visible:ring-2 focus-visible:ring-glitch-accent"
        aria-label={t("workspace.switcher")}
        onClick={() => setOpen(true)}
      >
        <Search className="size-3.5 shrink-0" aria-hidden />
        <span className="truncate">{t("workspace.findChannel")}</span>
      </button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{t("workspace.jumpToChannel")}</DialogTitle>
          </DialogHeader>
          <Input
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder={t("workspace.searchChannels")}
            autoFocus
            className="mb-2"
          />
          <ul className="max-h-64 overflow-y-auto" role="listbox">
            {channels.map((c) => (
              <li key={c.id}>
                <button
                  type="button"
                  className="flex w-full items-center gap-2 rounded-lg px-2 py-2 text-left text-sm hover:bg-glitch-surface"
                  onClick={() => {
                    setOpen(false);
                    setQ("");
                    router.push(
                      `/app/communities/${community.slug}/channels/${c.id}`,
                    );
                  }}
                >
                  <span className="text-glitch-muted">#</span>
                  <span className="truncate text-glitch-text">{c.name}</span>
                  <span className="ml-auto text-[10px] text-glitch-muted">
                    {c.channelType}
                  </span>
                </button>
              </li>
            ))}
            {channels.length === 0 ? (
              <li className="px-2 py-4 text-center text-sm text-glitch-muted">
                {t("workspace.noChannelsMatch")}
              </li>
            ) : null}
          </ul>
        </DialogContent>
      </Dialog>
    </>
  );
}
