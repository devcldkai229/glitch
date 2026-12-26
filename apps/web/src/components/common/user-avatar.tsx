"use client";

import { useMemo } from "react";

import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { dicebearPreviewUrl } from "@/lib/dicebear";
import { uploadedAvatar } from "@/lib/profile/avatar-ref";
import { cn } from "@/lib/utils";

const SIZES = { xs: "size-6", sm: "size-8", md: "size-10", lg: "size-14", xl: "size-20" } as const;

/** Deterministic hue for a lettermark so the same person keeps one colour. */
function hueOf(seed: string): number {
  let h = 0;
  for (let i = 0; i < seed.length; i++) h = (h * 31 + seed.charCodeAt(i)) % 360;
  return h;
}

function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return "?";
  return (parts[0][0] + (parts.length > 1 ? parts[parts.length - 1][0] : "")).toUpperCase();
}

/**
 * Person avatar from the profile's `avatarSeed` (see avatar-ref.ts): the
 * uploaded image, the DiceBear drawing, or a coloured lettermark when there is
 * neither or the image fails to load.
 */
export function UserAvatar({
  name,
  dicebearSeed,
  size = "md",
  status,
  className,
}: {
  name: string;
  dicebearSeed?: string | null;
  size?: keyof typeof SIZES;
  status?: "online" | "idle" | "offline";
  className?: string;
}) {
  const src = useMemo(() => uploadedAvatar(dicebearSeed) ?? (dicebearSeed ? dicebearPreviewUrl(dicebearSeed) : null), [dicebearSeed]);
  const hue = hueOf(name || "?");
  return (
    <span className={cn("relative inline-flex shrink-0", className)}>
      <Avatar className={SIZES[size]}>
        {src ? <AvatarImage src={src} alt="" /> : null}
        <AvatarFallback style={{ backgroundColor: `hsl(${hue} 55% 32%)`, color: "white" }}>{initials(name)}</AvatarFallback>
      </Avatar>
      {status ? (
        <span
          aria-label={status}
          className={cn(
            "absolute -right-0.5 -bottom-0.5 size-3 rounded-full ring-2 ring-glitch-surface",
            status === "online" ? "bg-glitch-success" : status === "idle" ? "bg-glitch-warning" : "bg-glitch-muted",
          )}
        />
      ) : null}
    </span>
  );
}

/** Community icon: rounded square with initials (icon upload is shown when present). */
export function CommunityIcon({ name, imageUrl, size = "md", active = false, className }: {
  name: string;
  imageUrl?: string | null;
  size?: "sm" | "md" | "lg";
  active?: boolean;
  className?: string;
}) {
  const hue = hueOf(name);
  const dims = size === "sm" ? "size-9 text-xs" : size === "lg" ? "size-16 text-lg" : "size-12 text-sm";
  return (
    <span
      className={cn(
        "grid shrink-0 place-items-center overflow-hidden font-display font-semibold text-white transition-all duration-200",
        active ? "rounded-2xl" : "rounded-[1.4rem] hover:rounded-2xl",
        dims,
        className,
      )}
      style={imageUrl ? undefined : { background: `linear-gradient(135deg, hsl(${hue} 60% 42%), hsl(${(hue + 40) % 360} 60% 30%))` }}
    >
      {/* eslint-disable-next-line @next/next/no-img-element -- signed LocalStack URL, not optimizable */}
      {imageUrl ? <img src={imageUrl} alt="" className="size-full object-cover" /> : initials(name)}
    </span>
  );
}
