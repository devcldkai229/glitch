"use client";

import Image from "next/image";
import Link from "next/link";
import { motion, useReducedMotion } from "motion/react";

import { getTopic, type TopicKey } from "@/data/onboarding/topics";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

export function InterestCollection({
  interests,
  className,
}: {
  interests: TopicKey[];
  className?: string;
}) {
  const t = useT();
  const reduced = useReducedMotion();

  if (interests.length === 0) {
    return (
      <div className={cn("space-y-3", className)}>
        <p className="text-sm text-glitch-muted">
          {t("profileView.noInterests")}
        </p>
        <Link
          href="/app/profile/interests"
          className="text-sm text-glitch-accent hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
        >
          {t("profileView.editInterests")}
        </Link>
      </div>
    );
  }

  return (
    <div className={cn("space-y-4", className)}>
      <ul className="flex flex-wrap gap-3">
        {interests.map((key, i) => {
          const topic = getTopic(key);
          return (
            <motion.li
              key={key}
              initial={reduced ? false : { opacity: 0, y: 10 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ delay: reduced ? 0 : i * 0.04, duration: 0.35 }}
              whileHover={reduced ? undefined : { y: -4, rotate: i % 2 === 0 ? -1.5 : 1.5 }}
              className="group relative w-[7.5rem] shrink-0 overflow-hidden rounded-sm border border-[#ebe6dc]/70 bg-[#ebe6dc] shadow-[0_8px_24px_rgba(0,0,0,0.35)] sm:w-32"
            >
              <div className="relative aspect-[4/5] w-full">
                <Image
                  src={topic.imageSrc}
                  alt={topic.alt}
                  fill
                  sizes="128px"
                  className="object-cover transition-transform duration-300 group-hover:scale-[1.04]"
                  draggable={false}
                />
              </div>
              <p className="truncate bg-[#ebe6dc] px-2 py-1.5 text-center text-[11px] font-medium text-[#1a1a1a]">
                {t(`topics.labels.${topic.key}`)}
              </p>
            </motion.li>
          );
        })}
      </ul>
      <Link
        href="/app/profile/interests"
        className="inline-flex text-sm text-glitch-accent hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
      >
        {t("profileView.editInterests")}
      </Link>
    </div>
  );
}
