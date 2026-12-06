"use client";

import { useState } from "react";
import { Menu } from "lucide-react";

import { ChannelTree } from "@/components/community/workspace/channel-tree";
import { CommunityNavHeader } from "@/components/community/workspace/community-nav-header";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import type { CommunityWorld } from "@/data/community/types";
import { useT } from "@/i18n/provider";

export function WorkspaceMobileNav({
  community,
}: {
  community: CommunityWorld;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);

  return (
    <>
      <Button
        type="button"
        variant="outline"
        size="icon-sm"
        className="border-glitch-border"
        aria-label={t("workspace.openChannelList")}
        onClick={() => setOpen(true)}
      >
        <Menu className="size-4" />
      </Button>
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent side="left" className="w-[300px] p-0">
          <SheetHeader className="sr-only">
            <SheetTitle>{community.name} channels</SheetTitle>
          </SheetHeader>
          <div className="flex h-full flex-col overflow-hidden">
            <CommunityNavHeader community={community} />
            <div
              className="min-h-0 flex-1 overflow-y-auto px-2 pb-4"
              onClick={() => setOpen(false)}
            >
              <ChannelTree community={community} />
            </div>
          </div>
        </SheetContent>
      </Sheet>
    </>
  );
}
