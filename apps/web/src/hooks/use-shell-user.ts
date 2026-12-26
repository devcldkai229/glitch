"use client";

import { useMemo } from "react";

import { useShell } from "@/hooks/bff/use-shell";
import { dicebearPreviewUrl } from "@/lib/dicebear";
import { uploadedAvatar } from "@/lib/profile/avatar-ref";
import type { ShellUser } from "@/lib/shell/types";

/** The signed-in user from the shell aggregate (null while loading or unavailable). */
export function useShellUser(): ShellUser | null {
  const me = useShell().data?.me;
  return useMemo(() => {
    if (!me) return null;
    return {
      id: me.id,
      displayName: me.displayName,
      username: me.handle,
      avatar: uploadedAvatar(me.avatarSeed) ?? dicebearPreviewUrl(me.avatarSeed ?? me.handle ?? me.id),
    };
  }, [me]);
}
