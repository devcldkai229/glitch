"use client";

import Image from "next/image";

import type { CommunityPreview } from "@/data/home/types";
import { communityAccentClass } from "@/lib/home/community-accent";
import { cn } from "@/lib/utils";

export function CommunityBrandBadge({
  community,
  size = "md",
  className,
}: {
  community: CommunityPreview;
  size?: "sm" | "md" | "lg";
  className?: string;
}) {
  const dim =
    size === "sm" ? "size-8 text-xs" : size === "lg" ? "size-12 text-base" : "size-10 text-sm";

  if (community.coverImage) {
    return (
      <span
        className={cn(
          "relative shrink-0 overflow-hidden rounded-xl ring-1 ring-white/10",
          dim,
          className,
        )}
      >
        <Image
          src={community.coverImage}
          alt=""
          fill
          sizes="48px"
          className="pointer-events-none object-cover"
        />
      </span>
    );
  }

  return (
    <span
      className={cn(
        "flex shrink-0 items-center justify-center rounded-xl font-display font-semibold",
        dim,
        communityAccentClass(community.accent),
        className,
      )}
      aria-hidden
    >
      {community.lettermark}
    </span>
  );
}
