"use client";

import { useState, type ReactElement, type ReactNode } from "react";
import { MessageCircle, UserRound } from "lucide-react";
import { useAppSession } from "@/hooks/use-app-session";

import { UserAvatar } from "@/components/common/user-avatar";
import { DecoratedAvatar, ProfileDecor } from "@/components/cosmetics/decorations";
import { UserProfileDialog } from "@/components/profile/user-profile-card";
import { Button } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import type { WorkspaceMember } from "@/data/community/types";
import { useOpenDM } from "@/hooks/social/use-social";
import { useT } from "@/i18n/provider";

/**
 * Click an avatar or a name to see who that is: avatar, name, handle, role,
 * presence, and a link to their full profile (which applies Identity's
 * visibility rules). Shows only what the workspace already knows.
 */
export function MemberProfilePopover({
  member,
  online,
  children,
  trigger,
}: {
  member: WorkspaceMember | undefined;
  online?: boolean;
  /** Content of the trigger (avatar or name). */
  children: ReactNode;
  /** The trigger element; defaults to an unstyled button. */
  trigger?: ReactElement;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [full, setFull] = useState(false);
  const openDM = useOpenDM();
  const meId = useAppSession().data?.userId;
  if (!member) return <>{children}</>;
  return (
    <>
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          trigger ?? (
            <button
              type="button"
              className="cursor-pointer rounded-md outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
              aria-label={t("profileCard.open", { name: member.displayName })}
            />
          )
        }
      >
        {children}
      </PopoverTrigger>
      <PopoverContent side="right" align="start" sideOffset={8} className="w-72 overflow-visible bg-transparent p-0 ring-0 shadow-none">
        <ProfileDecor userId={member.id} className="shadow-xl">
        <div className="h-14 bg-linear-to-br from-glitch-accent/30 via-glitch-surface-2 to-glitch-surface" aria-hidden />
        <div className="-mt-8 px-4 pb-4">
          <DecoratedAvatar userId={member.id} size={56} animate="always">
            <UserAvatar
              name={member.displayName}
              dicebearSeed={member.avatarSeed}
              size="lg"
              status={online === undefined ? undefined : online ? "online" : "offline"}
              className="ring-4 ring-glitch-surface"
            />
          </DecoratedAvatar>
          <p className="mt-2 font-display text-lg leading-tight font-semibold text-glitch-text">{member.displayName}</p>
          <p className="font-mono text-[13px] text-glitch-muted">@{member.handle}</p>
          <div className="mt-2 flex flex-wrap gap-1.5 text-[11px]">
            {member.roleLabel ? (
              <span className="rounded bg-glitch-accent/15 px-1.5 py-0.5 font-semibold text-glitch-accent">
                {member.roleLabel}
              </span>
            ) : null}
            {online !== undefined ? (
              <span className="rounded bg-glitch-surface-2 px-1.5 py-0.5 text-glitch-muted">
                {t(online ? "common.online" : "common.offline")}
              </span>
            ) : null}
          </div>
          <div className="mt-4 flex gap-2">
            {member.id !== meId ? (
              <Button
                type="button"
                size="sm"
                className="flex-1 gap-1.5 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90"
                disabled={openDM.isPending}
                onClick={() => {
                  setOpen(false);
                  openDM.mutate(member.id);
                }}
              >
                <MessageCircle className="size-3.5" aria-hidden />
                {t("social.message")}
              </Button>
            ) : null}
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="flex-1 gap-1.5"
              onClick={() => {
                setOpen(false);
                setFull(true);
              }}
            >
              <UserRound className="size-3.5" aria-hidden />
              {t("profileCard.view")}
            </Button>
          </div>
        </div>
        </ProfileDecor>
      </PopoverContent>
    </Popover>
    <UserProfileDialog handle={member.handle} open={full} onOpenChange={setFull} contextCommunityId={member.communityId} />
    </>
  );
}
