"use client";

import { useState, type CSSProperties } from "react";

import { catVar, cropOf, primaryCategory, topicArt } from "@/lib/discovery/visual";
import type { CommunityCard } from "@/lib/discovery/types";
import { cn } from "@/lib/utils";

/**
 * Community artwork: the real uploaded banner when there is one, else the
 * licensed topic photo (crop varies per community so neighbours differ),
 * else a category gradient. A broken image (missing S3 object) falls back
 * one step instead of showing a hole.
 */
export function CommunityArtwork({
  community,
  className,
  sizes = "(max-width: 640px) 100vw, 480px",
  priority = false,
  scrim = "bottom",
}: {
  community: Pick<CommunityCard, "id" | "bannerUrl" | "topicKeys">;
  className?: string;
  sizes?: string;
  priority?: boolean;
  scrim?: "bottom" | "full" | "none";
}) {
  const [bannerFailed, setBannerFailed] = useState(false);
  const [artFailed, setArtFailed] = useState(false);
  const art = topicArt(community.topicKeys);
  const cat = catVar(primaryCategory(community.topicKeys));
  const src = community.bannerUrl && !bannerFailed ? community.bannerUrl : art && !artFailed ? art : null;
  const isBanner = src === community.bannerUrl;
  return (
    <div
      className={cn("relative overflow-hidden bg-glitch-surface-2", className)}
      style={{ "--cat": cat } as CSSProperties}
      aria-hidden
    >
      <div className="absolute inset-0 bg-[radial-gradient(120%_90%_at_10%_0%,color-mix(in_oklab,var(--cat)_45%,transparent),transparent_60%),linear-gradient(160deg,color-mix(in_oklab,var(--cat)_22%,var(--glitch-surface)),var(--glitch-bg))]" />
      {src ? (
        // eslint-disable-next-line @next/next/no-img-element -- BFF-streamed uploads and static topic art; sizes vary per card
        <img
          src={src}
          alt=""
          sizes={sizes}
          loading={priority ? "eager" : "lazy"}
          decoding="async"
          onError={() => (isBanner ? setBannerFailed(true) : setArtFailed(true))}
          className="absolute inset-0 size-full object-cover transition-transform duration-700 ease-out motion-safe:group-hover:scale-[1.04]"
          style={{ objectPosition: isBanner ? "50% 50%" : cropOf(community.id) }}
        />
      ) : null}
      {!isBanner && src ? (
        <div className="absolute inset-0 mix-blend-color opacity-30" style={{ background: "var(--cat)" }} />
      ) : null}
      {scrim === "bottom" ? (
        <div className="absolute inset-0 bg-linear-to-t from-glitch-bg/95 via-glitch-bg/35 to-transparent" />
      ) : scrim === "full" ? (
        <div className="absolute inset-0 bg-linear-to-r from-glitch-bg/95 via-glitch-bg/70 to-glitch-bg/10" />
      ) : null}
    </div>
  );
}

function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return "?";
  return (parts[0][0] + (parts.length > 1 ? parts[parts.length - 1][0] : "")).toUpperCase();
}

/** Community icon: real upload, else initials on the category colour. */
export function CommunityMark({
  community,
  size = "md",
  className,
}: {
  community: Pick<CommunityCard, "name" | "iconUrl" | "topicKeys">;
  size?: "sm" | "md" | "lg";
  className?: string;
}) {
  const [failed, setFailed] = useState(false);
  const dims = size === "sm" ? "size-8 text-[11px] rounded-lg" : size === "lg" ? "size-14 text-base rounded-2xl" : "size-11 text-sm rounded-xl";
  const cat = catVar(primaryCategory(community.topicKeys));
  return (
    <span
      className={cn("grid shrink-0 place-items-center overflow-hidden font-display font-bold text-white shadow-sm", dims, className)}
      style={{ background: `linear-gradient(140deg, color-mix(in oklab, ${cat} 85%, white 0%), color-mix(in oklab, ${cat} 45%, #0b0d10))` }}
      aria-hidden
    >
      {community.iconUrl && !failed ? (
        // eslint-disable-next-line @next/next/no-img-element -- BFF-streamed upload
        <img src={community.iconUrl} alt="" className="size-full object-cover" loading="lazy" onError={() => setFailed(true)} />
      ) : (
        initials(community.name)
      )}
    </span>
  );
}
