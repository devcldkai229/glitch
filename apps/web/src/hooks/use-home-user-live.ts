"use client";

import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { useSession } from "next-auth/react";

import type { HomeDataset, HomeUser } from "@/data/home/types";
import { getMe } from "@/lib/api/identity";
import { dicebearPreviewUrl } from "@/lib/dicebear";
import { isProfileLive } from "@/lib/profile/profile-client";
import { sessionCredential } from "@/lib/bff/session-shape";

/**
 * Overlay HomeDataset.user from Identity GET /me when profile mode is live.
 */
export function useHomeUserLive(base: HomeDataset): HomeDataset {
  const live = isProfileLive();
  const { data: session, status } = useSession();
  const accessToken = sessionCredential(session);

  const q = useQuery({
    queryKey: ["identity", "me", "home"],
    queryFn: async () => {
      if (!accessToken) throw new Error("Sign in required");
      return getMe(accessToken);
    },
    enabled: live && status === "authenticated" && Boolean(accessToken),
    staleTime: 60_000,
  });

  return useMemo(() => {
    if (!live || !q.data) return base;
    const me = q.data;
    const avatar =
      me.avatar_kind === "DICEBEAR"
        ? dicebearPreviewUrl(me.avatar_seed ?? me.handle)
        : base.user.avatar;
    const user: HomeUser = {
      id: me.id,
      displayName: me.display_name,
      username: me.handle,
      email: base.user.email,
      avatar,
      interests: base.user.interests,
    };
    return { ...base, user };
  }, [live, q.data, base]);
}
