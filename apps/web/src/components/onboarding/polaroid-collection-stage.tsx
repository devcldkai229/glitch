"use client";

import { AnimatePresence } from "motion/react";
import { useCallback, useMemo, useRef, useState } from "react";

import { PolaroidDraggable } from "@/components/onboarding/polaroid-draggable";
import { PolaroidInterestCard } from "@/components/onboarding/polaroid-interest-card";
import {
  getTopic,
  layoutForIndex,
  type TopicKey,
} from "@/data/onboarding/topics";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

type PolaroidCollectionStageProps = {
  topicKeys: TopicKey[];
  selectedTopicKeys: TopicKey[];
  onToggle: (key: TopicKey) => void;
  enableDrag: boolean;
  mobile: boolean;
  shuffleEpoch: number;
  className?: string;
};

function initialZMap(topicKeys: TopicKey[], mobile: boolean) {
  const next: Record<string, number> = {};
  topicKeys.forEach((key, i) => {
    next[key] = layoutForIndex(i, mobile).z;
  });
  return next;
}

export function PolaroidCollectionStage({
  topicKeys,
  selectedTopicKeys,
  onToggle,
  enableDrag,
  mobile,
  shuffleEpoch,
  className,
}: PolaroidCollectionStageProps) {
  const t = useT();
  const stageRef = useRef<HTMLDivElement>(null);
  const zBase = useRef(20);
  // Remount via key from parent when shuffleEpoch/mobile changes resets this.
  const [zMap, setZMap] = useState(() => initialZMap(topicKeys, mobile));
  const [revealedKeys, setRevealedKeys] = useState<ReadonlySet<string>>(
    () => new Set(),
  );

  const bringToFront = useCallback((key: TopicKey) => {
    zBase.current += 1;
    const nextZ = zBase.current;
    setZMap((prev) => {
      const prevZ = prev[key] ?? 0;
      const under = Object.entries(prev)
        .filter(([k, z]) => k !== key && z < prevZ)
        .map(([k]) => k);
      if (under.length > 0) {
        setRevealedKeys((r) => {
          const next = new Set(r);
          under.forEach((k) => next.add(k));
          return next;
        });
        window.setTimeout(() => {
          setRevealedKeys((r) => {
            const next = new Set(r);
            under.forEach((k) => next.delete(k));
            return next;
          });
        }, 520);
      }
      return { ...prev, [key]: nextZ };
    });
  }, []);

  const selectedSet = useMemo(
    () => new Set(selectedTopicKeys),
    [selectedTopicKeys],
  );

  return (
    <div
      ref={stageRef}
      className={cn(
        "relative h-full w-full overflow-hidden",
        "[perspective:1800px]",
        className,
      )}
      role="group"
      aria-label={t("onboarding.collectionLabel")}
    >
      <div
        className="pointer-events-none absolute inset-0"
        aria-hidden
        style={{
          background:
            "radial-gradient(ellipse 70% 55% at 50% 48%, rgba(28,24,20,0.9) 0%, rgba(10,11,13,0.4) 70%)",
        }}
      />

      <div
        className="pointer-events-none absolute inset-0"
        aria-hidden
        style={{
          background:
            "radial-gradient(ellipse 48% 42% at 50% 40%, rgba(255,236,210,0.16) 0%, rgba(255,220,180,0.06) 38%, transparent 68%)",
        }}
      />

      <div
        className="pointer-events-none absolute inset-0"
        aria-hidden
        style={{
          background:
            "radial-gradient(ellipse 85% 75% at 50% 45%, transparent 35%, rgba(6,7,9,0.55) 78%, rgba(6,7,9,0.88) 100%)",
        }}
      />

      <div
        className="pointer-events-none absolute inset-0 opacity-[0.04] mix-blend-overlay"
        aria-hidden
        style={{
          backgroundImage:
            "url(\"data:image/svg+xml,%3Csvg viewBox='0 0 256 256' xmlns='http://www.w3.org/2000/svg'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='0.9' numOctaves='3' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)'/%3E%3C/svg%3E\")",
        }}
      />

      <AnimatePresence mode="popLayout">
        {topicKeys.map((key, index) => {
          const topic = getTopic(key);
          const layout = layoutForIndex(index, mobile);
          const selected = selectedSet.has(key);

          return (
            <PolaroidDraggable
              key={key}
              constraintsRef={stageRef}
              zIndex={zMap[key] ?? layout.z}
              rotate={layout.rotate}
              leftPct={layout.leftPct}
              topPct={layout.topPct}
              enableDrag={enableDrag}
              selected={selected}
              label={t(`topics.labels.${topic.key}`)}
              shuffleEpoch={shuffleEpoch}
              onBringToFront={() => bringToFront(key)}
              onToggleSelect={() => onToggle(key)}
              className={cn(
                revealedKeys.has(key) &&
                  "brightness-[1.06] transition-[filter] duration-500",
              )}
            >
              <PolaroidInterestCard
                topic={topic}
                selected={selected}
                compact={mobile}
              />
            </PolaroidDraggable>
          );
        })}
      </AnimatePresence>
    </div>
  );
}
