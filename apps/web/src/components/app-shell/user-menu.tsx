"use client";

import { Bell, LogOut, Settings, UserRound, WalletCards } from "lucide-react";
import { useAppSession } from "@/hooks/use-app-session";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { useShell } from "@/components/app-shell/shell-context";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import type { ShellUser } from "@/lib/shell/types";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

type UserMenuProps = {
  user: ShellUser;
  /** Compact avatar-only trigger for the rail */
  compact?: boolean;
  className?: string;
};

export function UserMenu({ user, compact = false, className }: UserMenuProps) {
  const { status } = useAppSession();
  const { showNotice } = useShell();
  const router = useRouter();
  const [signingOut, setSigningOut] = useState(false);
  const hasSession = status === "authenticated";
  const t = useT();

  async function handleSignOut() {
    if (!hasSession || signingOut) return;
    setSigningOut(true);
    try {
      const res = await fetch("/api/auth/logout", {
        method: "POST",
        headers: { Accept: "application/json" },
      });
      let cognitoLogoutUrl: string | undefined;
      try {
        const body = (await res.json()) as { cognitoLogoutUrl?: string };
        cognitoLogoutUrl = body.cognitoLogoutUrl;
      } catch {
        /* ignore */
      }
      if (cognitoLogoutUrl) {
        // Hosted UI logout is an absolute Cognito URL.
        window.location.href = cognitoLogoutUrl;
        return;
      }
      // A full load drops every in-memory cache (TanStack Query) of this account.
      window.location.replace("/login");
    } catch {
      setSigningOut(false);
      showNotice(t("account.signOutFailedTitle"), t("account.signOutFailedBody"));
    }
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            variant="ghost"
            size={compact ? "icon" : "default"}
            className={cn(
              compact
                ? "size-11 rounded-xl p-0"
                : "h-9 gap-2 rounded-lg px-2",
              className,
            )}
            aria-label={t("account.menuFor", { name: user.displayName })}
          />
        }
      >
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={user.avatar}
          alt=""
          className={cn(
            "rounded-full ring-1 ring-glitch-border",
            compact ? "size-8" : "size-7",
          )}
        />
        {!compact ? (
          <span className="hidden max-w-[7rem] truncate text-left text-sm sm:inline">
            {user.displayName}
          </span>
        ) : null}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" side="top" className="min-w-52">
        <DropdownMenuGroup>
          <DropdownMenuLabel className="font-normal">
            <div className="flex flex-col gap-0.5">
              <span className="text-sm font-medium text-glitch-text">
                {user.displayName}
              </span>
              <span className="font-mono text-xs text-glitch-muted">
                @{user.username}
              </span>
            </div>
          </DropdownMenuLabel>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuGroup>
          <DropdownMenuItem onClick={() => router.push("/app/profile")}>
            <UserRound />
            {t("account.viewProfile")}
          </DropdownMenuItem>
          <DropdownMenuItem
            onClick={() => router.push("/app/profile/settings")}
          >
            <Settings />
            {t("account.settings")}
          </DropdownMenuItem>
          <DropdownMenuItem onClick={() => router.push("/app/profile/settings/notifications")}>
            <Bell />
            {t("account.notifications")}
          </DropdownMenuItem>
          <DropdownMenuItem onClick={() => router.push("/app/membership")}>
            <WalletCards />
            {t("account.membership")}
          </DropdownMenuItem>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuGroup>
          <DropdownMenuItem
            variant="destructive"
            disabled={!hasSession || signingOut}
            onClick={() => void handleSignOut()}
          >
            <LogOut />
            {hasSession
              ? signingOut
                ? t("account.signingOut")
                : t("account.signOut")
              : t("account.signInToSignOut")}
          </DropdownMenuItem>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
