"use client";

import Image from "next/image";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";

import { getTopic, type TopicKey } from "@/data/onboarding/topics";
import { cn } from "@/lib/utils";

const MAX_FAN = 5;

export function SelectedInterestsFan({
  selectedTopicKeys,
  className,
}: {
  selectedTopicKeys: TopicKey[];
  className?: string;
}) {
  const reduced = useReducedMotion();
  const keys = selectedTopicKeys.slice(-MAX_FAN);
  if (keys.length === 0) return null;

  return (
    <ul
      className={cn("relative flex h-9 items-center", className)}
      aria-hidden
    >
      <AnimatePresence initial={false} mode="popLayout">
        {keys.map((key, i) => {
          const topic = getTopic(key);
          const offset = i - (keys.length - 1) / 2;
          return (
            <motion.li
              key={key}
              layout={!reduced}
              initial={reduced ? false : { opacity: 0, y: 8, scale: 0.85 }}
              animate={{
                opacity: 1,
                y: 0,
                scale: 1,
                rotate: offset * 6,
                x: offset * 10,
              }}
              exit={reduced ? undefined : { opacity: 0, scale: 0.8 }}
              transition={{ type: "spring", stiffness: 420, damping: 28 }}
              className="relative -ml-2 first:ml-0 size-9 overflow-hidden rounded-[2px] border border-[#ebe6dc]/80 bg-[#ebe6dc] shadow-[0_4px_12px_rgba(0,0,0,0.45)]"
              style={{ zIndex: i + 1 }}
            >
              <Image
                src={topic.imageSrc}
                alt=""
                fill
                sizes="36px"
                className="object-cover"
                draggable={false}
              />
            </motion.li>
          );
        })}
      </AnimatePresence>
    </ul>
  );
}
