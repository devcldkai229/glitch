"use client";

import { useCallback, useMemo, useRef, useState } from "react";

import { PolaroidDraggable } from "@/components/onboarding/polaroid-draggable";
import { PolaroidInterestCard } from "@/components/onboarding/polaroid-interest-card";
import {
  getTopic,
  layoutForIndex,
  type TopicKey,
} from "@/data/onboarding/topics";
import { cn } from "@/lib/utils";

type PolaroidCollectionStageProps = {
  topicKeys: TopicKey[];
  selectedTopicKeys: TopicKey[];
  onToggle: (key: TopicKey) => void;
  enableDrag: boolean;
  mobile: boolean;
  /** Increment to remount cards and reset drag offsets */
  layoutEpoch: number;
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
  layoutEpoch,
  className,
}: PolaroidCollectionStageProps) {
  const stageRef = useRef<HTMLDivElement>(null);
  const zBase = useRef(20);
  // Parent remounts this stage via `key` when collection/layout changes.
  const [zMap, setZMap] = useState(() => initialZMap(topicKeys, mobile));

  const bringToFront = useCallback((key: TopicKey) => {
    zBase.current += 1;
    const next = zBase.current;
    setZMap((prev) => ({ ...prev, [key]: next }));
  }, []);

  const selectedSet = useMemo(
    () => new Set(selectedTopicKeys),
    [selectedTopicKeys],
  );

  return (
    <div
      ref={stageRef}
      className={cn(
        "relative h-full min-h-[28rem] w-full overflow-visible sm:min-h-[32rem]",
        // Desk surface atmosphere
        "rounded-sm",
        className,
      )}
      role="group"
      aria-label="Interest photo collection"
    >
      <div
        className="pointer-events-none absolute inset-0 rounded-sm opacity-40"
        style={{
          background:
            "radial-gradient(ellipse at 50% 40%, rgba(40,44,52,0.9) 0%, rgba(11,13,16,0.2) 70%)",
        }}
        aria-hidden
      />

      {topicKeys.map((key, index) => {
        const topic = getTopic(key);
        const layout = layoutForIndex(index, mobile);
        const selected = selectedSet.has(key);
        return (
          <PolaroidDraggable
            key={`${layoutEpoch}-${key}`}
            layoutKey={`${layoutEpoch}-${key}`}
            constraintsRef={stageRef}
            zIndex={zMap[key] ?? layout.z}
            rotate={layout.rotate}
            enableDrag={enableDrag}
            selected={selected}
            label={topic.label}
            onBringToFront={() => bringToFront(key)}
            onToggleSelect={() => onToggle(key)}
            style={{
              left: `${layout.leftPct}%`,
              top: `${layout.topPct}%`,
            }}
          >
            <PolaroidInterestCard
              topic={topic}
              selected={selected}
              compact={mobile}
            />
          </PolaroidDraggable>
        );
      })}
    </div>
  );
}
