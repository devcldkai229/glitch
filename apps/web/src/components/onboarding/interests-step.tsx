"use client";

import { useCallback, useEffect, useMemo, useState } from "react";

import { PolaroidCollectionStage } from "@/components/onboarding/polaroid-collection-stage";
import { TopicListPicker } from "@/components/onboarding/topic-list-picker";
import { Button } from "@/components/ui/button";
import {
  allTopicKeys,
  pickCollection,
  type TopicKey,
} from "@/data/onboarding/topics";
import { useOnboardingStore } from "@/stores/onboarding-store";
import { cn } from "@/lib/utils";

const DESKTOP_COUNT = 12;
const MOBILE_COUNT = 4;

type ViewMode = "photos" | "list";

export function InterestsStep() {
  const { selectedTopicKeys, toggleTopic, setStep } = useOnboardingStore();
  const [enableDrag, setEnableDrag] = useState(false);
  const [mobile, setMobile] = useState(false);
  const [viewMode, setViewMode] = useState<ViewMode>("photos");
  const [layoutEpoch, setLayoutEpoch] = useState(0);
  const [seed, setSeed] = useState(42);
  const [visibleKeys, setVisibleKeys] = useState<TopicKey[]>(() =>
    pickCollection(new Set(), DESKTOP_COUNT, 42),
  );
  const [seen, setSeen] = useState<Set<string>>(
    () => new Set(pickCollection(new Set(), DESKTOP_COUNT, 42)),
  );

  useEffect(() => {
    const mqDrag = window.matchMedia("(min-width: 768px) and (pointer: fine)");
    const mqMobile = window.matchMedia("(max-width: 767px)");
    const onDragChange = () => setEnableDrag(mqDrag.matches);
    const onMobileChange = () => setMobile(mqMobile.matches);
    onDragChange();
    onMobileChange();
    mqDrag.addEventListener("change", onDragChange);
    mqMobile.addEventListener("change", onMobileChange);
    return () => {
      mqDrag.removeEventListener("change", onDragChange);
      mqMobile.removeEventListener("change", onMobileChange);
    };
  }, []);

  const displayKeys = useMemo(
    () => visibleKeys.slice(0, mobile ? MOBILE_COUNT : DESKTOP_COUNT),
    [visibleKeys, mobile],
  );

  const shuffle = useCallback(() => {
    const nextSeed = seed + 97;
    setSeed(nextSeed);
    const next = pickCollection(seen, DESKTOP_COUNT, nextSeed);
    setVisibleKeys(next);
    setSeen((s) => {
      const merged = new Set(s);
      next.forEach((k) => merged.add(k));
      if (merged.size >= allTopicKeys().length) {
        return new Set(next);
      }
      return merged;
    });
    setLayoutEpoch((e) => e + 1);
  }, [seen, seed]);

  const resetLayout = useCallback(() => {
    setLayoutEpoch((e) => e + 1);
  }, []);

  const pickedLabel = useMemo(() => {
    const n = selectedTopicKeys.length;
    if (n === 0) return "0 picked";
    return `${n} picked`;
  }, [selectedTopicKeys.length]);

  const seenCount = seen.size;
  const total = allTopicKeys().length;
  const isPhotos = viewMode === "photos";

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3">
      <div className="flex shrink-0 flex-wrap items-end justify-between gap-3">
        <div>
          <p className="text-xs tracking-wide text-glitch-muted">02 / 03</p>
          <h1 className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl">
            What are you into?
          </h1>
          <p className="mt-1 text-sm text-glitch-muted">
            {isPhotos
              ? "Tap to pick. Drag or fling to explore."
              : "Browse every topic and tap to pick."}
          </p>
        </div>

        <div className="flex items-center gap-3">
          <div
            className="inline-flex rounded-md border border-glitch-border bg-glitch-surface/60 p-0.5"
            role="group"
            aria-label="Interest view mode"
          >
            <button
              type="button"
              onClick={() => setViewMode("photos")}
              aria-pressed={isPhotos}
              className={cn(
                "rounded px-2.5 py-1.5 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                isPhotos
                  ? "bg-glitch-accent/20 text-glitch-accent"
                  : "text-glitch-muted hover:text-glitch-text",
              )}
            >
              Photos
            </button>
            <button
              type="button"
              onClick={() => setViewMode("list")}
              aria-pressed={!isPhotos}
              className={cn(
                "rounded px-2.5 py-1.5 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                !isPhotos
                  ? "bg-glitch-accent/20 text-glitch-accent"
                  : "text-glitch-muted hover:text-glitch-text",
              )}
            >
              List
            </button>
          </div>
          <p className="shrink-0 text-sm text-glitch-accent" aria-live="polite">
            {pickedLabel}
          </p>
        </div>
      </div>

      <div className="relative min-h-0 flex-1">
        {isPhotos ? (
          <PolaroidCollectionStage
            key={`${layoutEpoch}-${mobile}-${displayKeys.join("|")}`}
            topicKeys={displayKeys}
            selectedTopicKeys={selectedTopicKeys}
            onToggle={toggleTopic}
            enableDrag={enableDrag}
            mobile={mobile}
            layoutEpoch={layoutEpoch}
            className="h-[min(62vh,36rem)] sm:h-[min(68vh,40rem)]"
          />
        ) : (
          <TopicListPicker
            selectedTopicKeys={selectedTopicKeys}
            onToggle={toggleTopic}
          />
        )}
      </div>

      <div className="relative z-50 flex shrink-0 flex-wrap items-center justify-between gap-3 border-t border-glitch-border/60 pt-3">
        <Button
          type="button"
          variant="outline"
          className="h-10"
          onClick={() => setStep(1, -1)}
        >
          Back
        </Button>

        <div className="flex flex-wrap items-center gap-2 sm:gap-3">
          {isPhotos ? (
            <>
              <button
                type="button"
                onClick={resetLayout}
                className="text-xs text-glitch-muted underline-offset-4 hover:text-glitch-text hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
              >
                Reset layout
              </button>
              <Button
                type="button"
                variant="outline"
                className="h-10"
                onClick={shuffle}
              >
                Shuffle
              </Button>
              <span className="hidden text-xs text-glitch-muted sm:inline">
                {seenCount}/{total}
              </span>
            </>
          ) : (
            <span className="text-xs text-glitch-muted">{total} topics</span>
          )}
          <button
            type="button"
            onClick={() => setStep(3, 1)}
            className="text-sm text-glitch-muted underline-offset-4 hover:text-glitch-text hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
          >
            Skip
          </button>
          <Button
            type="button"
            className="h-10 px-5"
            onClick={() => setStep(3, 1)}
          >
            Continue →
          </Button>
        </div>
      </div>
    </div>
  );
}
