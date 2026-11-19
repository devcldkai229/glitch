"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useSession } from "next-auth/react";

import { PolaroidCollectionStage } from "@/components/onboarding/polaroid-collection-stage";
import { SelectedInterestsFan } from "@/components/onboarding/selected-interests-fan";
import { TopicListPicker } from "@/components/onboarding/topic-list-picker";
import { Button } from "@/components/ui/button";
import {
  allTopicKeys,
  pickCollection,
  type TopicKey,
} from "@/data/onboarding/topics";
import { listOnboardingTopics } from "@/lib/api/identity";
import { useOnboardingStore } from "@/stores/onboarding-store";
import { cn } from "@/lib/utils";
import { sessionCredential } from "@/lib/bff/session-shape";

const DESKTOP_COUNT = 12;
const MOBILE_COUNT = 5;

type ViewMode = "photos" | "list";

export function InterestsStep() {
  const { data: session } = useSession();
  const { selectedTopicKeys, toggleTopic, setStep } = useOnboardingStore();
  const [enableDrag, setEnableDrag] = useState(false);
  const [mobile, setMobile] = useState(false);
  const [viewMode, setViewMode] = useState<ViewMode>("photos");
  const [shuffleEpoch, setShuffleEpoch] = useState(0);
  const [seed, setSeed] = useState(42);
  const [visibleKeys, setVisibleKeys] = useState<TopicKey[]>(() =>
    pickCollection(new Set(), DESKTOP_COUNT, 42),
  );
  const [seen, setSeen] = useState<Set<string>>(
    () => new Set(pickCollection(new Set(), DESKTOP_COUNT, 42)),
  );
  const [catalogNote, setCatalogNote] = useState<string | null>(null);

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

  useEffect(() => {
    if (!sessionCredential(session)) return;
    let cancelled = false;
    void listOnboardingTopics(sessionCredential(session)!)
      .then((res) => {
        if (cancelled) return;
        const remote = new Set(res.topics.map((t) => t.key));
        const local = allTopicKeys();
        const overlap = local.filter((k) => remote.has(k));
        if (overlap.length > 0) {
          setCatalogNote(
            `Topic catalog synced with Identity (${overlap.length} keys overlap local UI).`,
          );
        }
      })
      .catch(() => {
        if (!cancelled) {
          setCatalogNote("Using local topic catalog (Identity topics unavailable).");
        }
      });
    return () => {
      cancelled = true;
    };
  }, [sessionCredential(session)]);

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
    setShuffleEpoch((e) => e + 1);
  }, [seen, seed]);

  const pickedLabel = useMemo(() => {
    const n = selectedTopicKeys.length;
    if (n === 0) return "0 interests picked";
    if (n === 1) return "1 interest picked";
    return `${n} interests picked`;
  }, [selectedTopicKeys.length]);

  const isPhotos = viewMode === "photos";

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="mb-2 shrink-0 sm:mb-3">
        <h1 className="font-display text-[1.45rem] leading-tight font-semibold tracking-tight text-glitch-text sm:text-[1.85rem] lg:text-[2rem]">
          Find what makes you, you.
        </h1>
        <p className="mt-1 max-w-xl text-sm text-glitch-muted">
          A world of interests. Pick yours.
        </p>
        {catalogNote ? (
          <p className="mt-1 text-xs text-glitch-muted/80">{catalogNote}</p>
        ) : null}
      </div>

      <div className="relative min-h-0 flex-1 overflow-hidden">
        {isPhotos ? (
          <PolaroidCollectionStage
            key={`${shuffleEpoch}-${mobile ? "m" : "d"}`}
            topicKeys={displayKeys}
            selectedTopicKeys={selectedTopicKeys}
            onToggle={toggleTopic}
            enableDrag={enableDrag}
            mobile={mobile}
            shuffleEpoch={shuffleEpoch}
            className="h-full"
          />
        ) : (
          <div className="h-full min-h-0 overflow-y-auto pr-1">
            <TopicListPicker
              selectedTopicKeys={selectedTopicKeys}
              onToggle={toggleTopic}
            />
          </div>
        )}
      </div>

      <div className="relative z-50 mt-2 flex shrink-0 flex-col gap-2.5 border-t border-white/[0.08] bg-glitch-bg/90 pt-2.5 backdrop-blur-sm sm:mt-3 sm:flex-row sm:items-center sm:justify-between sm:gap-4 sm:pt-3">
        <div className="flex items-center gap-3">
          <Button
            type="button"
            variant="outline"
            className="h-10"
            onClick={() => setStep(1, -1)}
          >
            ← Back
          </Button>
          <div className="flex min-w-0 items-center gap-2.5">
            <SelectedInterestsFan selectedTopicKeys={selectedTopicKeys} />
            <p
              className="truncate text-xs text-glitch-muted sm:text-sm"
              aria-live="polite"
            >
              {pickedLabel}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-end gap-2 sm:gap-3">
          {isPhotos ? (
            <>
              <button
                type="button"
                onClick={() => setViewMode("list")}
                className="text-xs text-glitch-muted underline-offset-4 hover:text-glitch-text hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
              >
                Browse all
              </button>
              <button
                type="button"
                onClick={shuffle}
                className={cn(
                  "h-10 rounded-md border border-glitch-border bg-glitch-surface/40 px-3 text-sm text-glitch-text",
                  "hover:bg-glitch-surface/70 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                )}
              >
                Shuffle ↗
              </button>
            </>
          ) : (
            <button
              type="button"
              onClick={() => setViewMode("photos")}
              className="text-xs text-glitch-muted underline-offset-4 hover:text-glitch-text hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
            >
              Back to photos
            </button>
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
