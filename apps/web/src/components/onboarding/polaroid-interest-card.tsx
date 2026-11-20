"use client";

import Image from "next/image";
import { Check } from "lucide-react";
import { motion } from "motion/react";

import type { OnboardingTopic } from "@/data/onboarding/topics";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

export function PolaroidInterestCard({
  topic,
  selected,
  compact,
}: {
  topic: OnboardingTopic;
  selected: boolean;
  compact?: boolean;
}) {
  const t = useT();
  return (
    <div
      className={cn(
        "relative flex flex-col bg-[#ebe6dc]",
        "shadow-[0_14px_36px_rgba(0,0,0,0.5),0_2px_6px_rgba(0,0,0,0.3)]",
        "ring-1 ring-black/12",
        compact
          ? "w-[10.5rem] p-2 pb-0"
          : "w-[12.5rem] p-2.5 pb-0 sm:w-[13.5rem] lg:w-[14.5rem]",
        selected &&
          "shadow-[0_16px_40px_rgba(0,0,0,0.55),0_0_0_1px_rgba(255,236,210,0.35)]",
      )}
    >
      {/* Paper grain */}
      <div
        className="pointer-events-none absolute inset-0 z-[1] opacity-[0.09] mix-blend-multiply"
        style={{
          backgroundImage:
            "url(\"data:image/svg+xml,%3Csvg viewBox='0 0 200 200' xmlns='http://www.w3.org/2000/svg'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='0.85' numOctaves='4' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)'/%3E%3C/svg%3E\")",
        }}
        aria-hidden
      />

      <div
        className={cn(
          "relative w-full overflow-hidden bg-[#141414]",
          compact ? "aspect-[4/5]" : "aspect-[3/4]",
        )}
      >
        <Image
          src={topic.imageSrc}
          alt={topic.alt}
          fill
          sizes={
            compact
              ? "176px"
              : "(max-width: 640px) 216px, (max-width: 1024px) 240px, 256px"
          }
          className="pointer-events-none object-cover"
          draggable={false}
          priority={false}
        />
        {/* Soft print vignette */}
        <div
          className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_at_center,transparent_55%,rgba(0,0,0,0.22)_100%)]"
          aria-hidden
        />
      </div>

      <div
        className={cn(
          "relative z-[1] flex items-center justify-center px-1",
          compact ? "min-h-11 py-2" : "min-h-12 py-2.5 sm:min-h-14",
        )}
      >
        <p
          className={cn(
            "text-center font-display font-medium tracking-tight text-[#1c1a17]",
            compact ? "text-xs" : "text-sm sm:text-[0.95rem]",
          )}
        >
          {t(`topics.labels.${topic.key}`)}
        </p>
      </div>

      {selected ? (
        <motion.span
          initial={false}
          animate={{ scale: 1, opacity: 1 }}
          transition={{ type: "spring", stiffness: 520, damping: 22 }}
          className={cn(
            "absolute top-3 right-3 z-[2] flex size-7 items-center justify-center",
            "rounded-full bg-[#1c1a17] text-[#ebe6dc]",
            "shadow-[0_4px_10px_rgba(0,0,0,0.4),0_0_0_2px_rgba(235,230,220,0.9)]",
            "rotate-[-8deg]",
          )}
          aria-hidden
        >
          <Check className="size-3.5 stroke-[3]" />
        </motion.span>
      ) : null}
    </div>
  );
}
