"use client";

import Image from "next/image";
import Link from "next/link";
import { Settings2, UserCircle2, Users } from "lucide-react";

import { LifecycleBadges } from "@/components/community/admin/lifecycle-badges";
import { ChannelSwitcher } from "@/components/community/workspace/channel-switcher";
import { buttonVariants } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import {
  canBanMembers,
  canCreateInvite,
  canManageChannels,
  canManageCommunity,
  canManageInvites,
  canManageMembersBit,
  canManageRoles,
  canModerateMembers,
  canViewAuditLog,
  WORKSPACE_PERSONAS,
} from "@/lib/community/permissions";
import { cn } from "@/lib/utils";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function CommunityNavHeader({ community }: { community: CommunityWorld }) {
  const { live, can, persona } = useLiveCommunityGate();
  const setPersona = useCommunityWorkspaceStore((s) => s.setPersona);

  const showChannels = live
    ? can("MANAGE_CHANNELS")
    : canManageChannels(persona);
  const showSettings = live
    ? can("MANAGE_COMMUNITY") ||
      can("MANAGE_ROLES") ||
      can("MANAGE_MEMBERS") ||
      can("MODERATE_MEMBERS") ||
      can("BAN_MEMBERS") ||
      can("CREATE_INVITE") ||
      can("MANAGE_INVITES") ||
      can("VIEW_AUDIT_LOG")
    : canManageCommunity(persona) ||
      canManageRoles(persona) ||
      canManageMembersBit(persona) ||
      canModerateMembers(persona) ||
      canBanMembers(persona) ||
      canManageInvites(persona) ||
      canViewAuditLog(persona) ||
      persona === "owner";
  const showInvites = live
    ? can("CREATE_INVITE") || can("MANAGE_INVITES")
    : canCreateInvite(persona) || canManageInvites(persona);

  return (
    <div className="border-b border-glitch-border/80 p-3">
      <div className="group relative mb-3 aspect-[1.85/1] overflow-hidden rounded-2xl ring-1 ring-glitch-border/50 transition motion-safe:hover:ring-glitch-accent/30">
        <Image
          src={community.coverImage}
          alt=""
          fill
          className="object-cover transition duration-500 motion-safe:group-hover:scale-[1.03]"
          sizes="300px"
          priority
        />
        <div className="absolute inset-0 bg-gradient-to-t from-glitch-bg via-glitch-bg/50 to-transparent" />
        <div className="absolute bottom-2.5 left-2.5 right-2.5">
          <div className="mb-1.5 flex flex-wrap gap-1">
            <LifecycleBadges communityId={community.id} />
          </div>
          <div className="flex items-end gap-2.5">
            <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-glitch-surface/90 font-display text-sm font-semibold text-glitch-text shadow-lg ring-1 ring-white/10 backdrop-blur">
              {community.lettermark}
            </span>
            <div className="min-w-0">
              <p className="font-display text-base font-semibold leading-tight text-glitch-text drop-shadow">
                {community.name}
              </p>
              <p className="mt-0.5 line-clamp-2 text-[11px] leading-snug text-glitch-muted">
                {community.description}
              </p>
            </div>
          </div>
        </div>
      </div>

      <div className="mb-2 flex items-center gap-1">
        {!live ? (
          <DropdownMenu>
            <DropdownMenuTrigger
              className={cn(
                buttonVariants({ variant: "outline", size: "sm" }),
                "h-8 flex-1 justify-start gap-1.5 border-glitch-border text-xs",
              )}
            >
              <UserCircle2 className="size-3.5" aria-hidden />
              {WORKSPACE_PERSONAS.find((p) => p.kind === persona)?.label}
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="min-w-48">
              {WORKSPACE_PERSONAS.map((p) => (
                <DropdownMenuItem
                  key={p.kind}
                  onClick={() => setPersona(p.kind)}
                  className="flex flex-col items-start gap-0.5"
                >
                  <span>{p.label}</span>
                  <span className="text-[10px] text-muted-foreground">
                    {p.hint}
                  </span>
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        ) : null}
        <ChannelSwitcher community={community} />
      </div>

      <div className="flex flex-wrap gap-1">
        <Link
          href={`/app/communities/${community.slug}/overview`}
          className={cn(
            buttonVariants({ variant: "ghost", size: "sm" }),
            "h-7 px-2 text-xs text-glitch-muted",
          )}
        >
          Home
        </Link>
        <Link
          href={`/app/communities/${community.slug}/members`}
          className={cn(
            buttonVariants({ variant: "ghost", size: "sm" }),
            "h-7 gap-1 px-2 text-xs text-glitch-muted",
          )}
        >
          <Users className="size-3" aria-hidden />
          Members
        </Link>
        {showChannels ? (
          <Link
            href={`/app/communities/${community.slug}/manage`}
            className={cn(
              buttonVariants({ variant: "ghost", size: "sm" }),
              "h-7 gap-1 px-2 text-xs text-glitch-muted",
            )}
          >
            <Settings2 className="size-3" aria-hidden />
            Channels
          </Link>
        ) : null}
        {showSettings ? (
          <Link
            href={`/app/communities/${community.slug}/settings`}
            className={cn(
              buttonVariants({ variant: "ghost", size: "sm" }),
              "h-7 px-2 text-xs text-glitch-muted",
            )}
          >
            Settings
          </Link>
        ) : !live ? (
          <Link
            href={`/app/communities/${community.slug}/settings/simulator`}
            className={cn(
              buttonVariants({ variant: "ghost", size: "sm" }),
              "h-7 px-2 text-xs text-glitch-muted",
            )}
          >
            Simulator
          </Link>
        ) : null}
        {showInvites ? (
          <Link
            href={`/app/communities/${community.slug}/settings/invites`}
            className={cn(
              buttonVariants({ variant: "ghost", size: "sm" }),
              "h-7 px-2 text-xs text-glitch-muted",
            )}
          >
            Invites
          </Link>
        ) : null}
      </div>
    </div>
  );
}
