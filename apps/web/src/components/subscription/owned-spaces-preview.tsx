"use client";

import Image from "next/image";

import { assetsForOwnedCount } from "@/data/subscription/membership-visual-assets";
import { cn } from "@/lib/utils";

export function OwnedSpacesPreview({
  ownedCount,
  previewLimit,
  planLabel,
}: {
  ownedCount: number;
  /** Hard limit for the selected plan preview (5 Free / 50 Plus). */
  previewLimit: number;
  planLabel: string;
}) {
  const occupied = assetsForOwnedCount(ownedCount);
  const remaining = Math.max(0, previewLimit - ownedCount);
  const ghostSlots = Math.min(remaining, previewLimit <= 5 ? remaining : 6);

  return (
    <div
      className={cn(
        "relative overflow-hidden rounded-2xl border border-glitch-border/60 bg-[#0e1117] p-4 sm:p-5",
        "motion-safe:transition-[box-shadow] motion-safe:duration-200",
      )}
    >
      <div className="mb-3 flex items-baseline justify-between gap-2">
        <div>
          <p className="text-[12px] text-glitch-muted">Your community spaces</p>
          <p className="font-display mt-0.5 text-xl font-semibold text-glitch-text sm:text-2xl">
            {ownedCount} of {previewLimit}
          </p>
        </div>
        <p className="rounded-md bg-white/5 px-2 py-1 text-[11px] text-glitch-muted">
          Preview · {planLabel}
        </p>
      </div>

      <div
        key={previewLimit}
        className="grid grid-cols-3 gap-2 sm:grid-cols-4 motion-safe:animate-in motion-safe:fade-in-0 motion-safe:duration-200"
      >
        {occupied.map((a) => (
          <div
            key={a.communityId}
            className="relative aspect-[4/3] overflow-hidden rounded-lg border border-white/10"
          >
            <Image
              src={a.coverImage}
              alt=""
              fill
              className="object-cover"
              sizes="160px"
            />
            <div className="absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/75 to-transparent px-1.5 py-1">
              <p className="truncate text-[10px] font-medium text-white">
                {a.name}
              </p>
            </div>
          </div>
        ))}
        {Array.from({ length: ghostSlots }).map((_, i) => (
          <div
            key={`ghost-${previewLimit}-${i}`}
            className={cn(
              "flex aspect-[4/3] items-center justify-center rounded-lg border border-dashed border-glitch-accent/35 bg-glitch-accent/5",
              "motion-safe:transition-opacity motion-safe:duration-200",
            )}
            aria-hidden
          >
            <span className="font-mono text-[10px] text-glitch-accent/80">
              open
            </span>
          </div>
        ))}
      </div>

      <p className="mt-3 text-[13px] leading-snug text-glitch-muted">
        {previewLimit > 5 ? (
          <>
            Plus keeps your {ownedCount} spaces and opens{" "}
            <span className="text-glitch-text">
              +{previewLimit - ownedCount} more capacity
            </span>{" "}
            — you do not need fifty communities today.
          </>
        ) : (
          <>
            Free includes up to {previewLimit} communities you own. Select Plus
            to see the expanded capacity preview.
          </>
        )}
      </p>
    </div>
  );
}
