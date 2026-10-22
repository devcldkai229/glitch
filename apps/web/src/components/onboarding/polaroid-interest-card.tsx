"use client";

import Image from "next/image";
import { Check } from "lucide-react";

import type { OnboardingTopic } from "@/data/onboarding/topics";
import { cn } from "@/lib/utils";

export function PolaroidInterestCard({
  topic,
  selected,
  compact,
}: {
  topic: OnboardingTopic;
  selected: boolean;
  compact?: boolean;
}) {
  return (
    <div
      className={cn(
        "relative flex flex-col bg-[#ebe6dc] p-2 shadow-[0_12px_28px_rgba(0,0,0,0.45)]",
        "ring-1 ring-black/10",
        compact ? "w-[9.5rem]" : "w-[11.5rem] sm:w-[13rem]",
        selected && "ring-2 ring-glitch-accent shadow-[0_14px_32px_rgba(126,182,255,0.25)]",
      )}
    >
      {/* Subtle paper grain */}
      <div
        className="pointer-events-none absolute inset-0 opacity-[0.07] mix-blend-multiply"
        style={{
          backgroundImage:
            "url(\"data:image/svg+xml,%3Csvg viewBox='0 0 200 200' xmlns='http://www.w3.org/2000/svg'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='0.9' numOctaves='4' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)'/%3E%3C/svg%3E\")",
        }}
        aria-hidden
      />

      <div
        className={cn(
          "relative w-full overflow-hidden bg-[#1a1a1a]",
          compact ? "aspect-[4/5]" : "aspect-[4/5]",
        )}
      >
        <Image
          src={topic.imageSrc}
          alt={topic.alt}
          fill
          sizes="(max-width: 640px) 152px, 208px"
          className="object-cover"
          draggable={false}
          priority={false}
        />
      </div>

      <div className="relative mt-2 flex min-h-10 items-center justify-center px-1 pb-1">
        <p
          className={cn(
            "text-center font-display font-medium tracking-tight text-[#1c1a17]",
            compact ? "text-xs" : "text-sm",
          )}
        >
          {topic.label}
        </p>
      </div>

      {selected ? (
        <span
          className="absolute top-3 right-3 flex size-7 items-center justify-center rounded-full bg-glitch-accent text-glitch-bg shadow-md"
          aria-hidden
        >
          <Check className="size-3.5 stroke-[3]" />
        </span>
      ) : null}
    </div>
  );
}
