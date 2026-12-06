"use client";

import {
  DICEBEAR_SEEDS,
  DICEBEAR_STYLE,
  dicebearPreviewUrl,
} from "@/lib/dicebear";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

export function DiceBearAvatarPicker({
  selectedSeed,
  onSelect,
}: {
  selectedSeed: string | null;
  onSelect: (seed: string, previewUrl: string) => void;
}) {
  const t = useT();
  return (
    <div>
      <p className="mb-3 text-sm font-medium text-glitch-text">
        {t("onboarding.orDicebear")}
      </p>
      <ul
        className="grid grid-cols-4 gap-2 sm:grid-cols-4 md:grid-cols-4"
        role="listbox"
        aria-label={t("onboarding.dicebearLabel")}
      >
        {DICEBEAR_SEEDS.map((seed) => {
          const url = dicebearPreviewUrl(seed);
          const selected = selectedSeed === seed;
          return (
            <li key={seed}>
              <button
                type="button"
                role="option"
                aria-selected={selected}
                aria-label={`Avatar ${seed}`}
                onClick={() =>
                  onSelect(seed, url)
                }
                className={cn(
                  "aspect-square w-full overflow-hidden rounded-full border-2 p-0.5 transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                  selected
                    ? "border-glitch-accent ring-2 ring-glitch-accent/30"
                    : "border-glitch-border hover:border-glitch-muted",
                )}
              >
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src={url}
                  alt=""
                  className="size-full rounded-full object-cover"
                  data-style={DICEBEAR_STYLE}
                />
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
