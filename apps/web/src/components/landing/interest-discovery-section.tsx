"use client";

import { useState } from "react";

import { interests, type InterestId } from "@/data/landing/interests";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

function InterestPattern({
  pattern,
  accent,
}: {
  pattern: "grid" | "layers" | "network";
  accent: string;
}) {
  if (pattern === "grid") {
    return (
      <svg className="absolute inset-0 h-full w-full opacity-40" aria-hidden>
        <defs>
          <pattern id="tech-grid" width="24" height="24" patternUnits="userSpaceOnUse">
            <path
              d="M24 0H0V24"
              fill="none"
              stroke={accent}
              strokeWidth="0.5"
              opacity="0.5"
            />
          </pattern>
        </defs>
        <rect width="100%" height="100%" fill="url(#tech-grid)" />
      </svg>
    );
  }

  if (pattern === "layers") {
    return (
      <svg className="absolute inset-0 h-full w-full opacity-50" aria-hidden>
        <rect x="12%" y="28%" width="76%" height="12%" rx="4" fill={accent} opacity="0.25" />
        <rect x="18%" y="44%" width="64%" height="12%" rx="4" fill={accent} opacity="0.4" />
        <rect x="24%" y="60%" width="52%" height="12%" rx="4" fill={accent} opacity="0.55" />
      </svg>
    );
  }

  return (
    <svg className="absolute inset-0 h-full w-full opacity-50" aria-hidden>
      <circle cx="30%" cy="40%" r="4" fill={accent} />
      <circle cx="55%" cy="28%" r="3" fill={accent} opacity="0.8" />
      <circle cx="70%" cy="55%" r="5" fill={accent} opacity="0.7" />
      <circle cx="42%" cy="68%" r="3.5" fill={accent} />
      <path
        d="M30% 40% L55% 28% L70% 55% L42% 68% Z"
        fill="none"
        stroke={accent}
        strokeWidth="1"
        opacity="0.6"
        vectorEffect="non-scaling-stroke"
      />
      <line x1="30%" y1="40%" x2="55%" y2="28%" stroke={accent} strokeWidth="1" opacity="0.5" />
      <line x1="55%" y1="28%" x2="70%" y2="55%" stroke={accent} strokeWidth="1" opacity="0.5" />
      <line x1="70%" y1="55%" x2="42%" y2="68%" stroke={accent} strokeWidth="1" opacity="0.5" />
      <line x1="42%" y1="68%" x2="30%" y2="40%" stroke={accent} strokeWidth="1" opacity="0.5" />
    </svg>
  );
}

export function InterestDiscoverySection() {
  const t = useT();
  const [selected, setSelected] = useState<InterestId[]>([]);

  const toggle = (id: InterestId) => {
    setSelected((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id],
    );
  };

  return (
    <section
      id="discover"
      className="relative scroll-mt-20 border-t border-glitch-border/60 py-24 sm:py-32"
      aria-labelledby="discover-heading"
    >
      <div className="mx-auto max-w-6xl px-4 sm:px-6 lg:px-8">
        <div className="grid gap-12 lg:grid-cols-[1fr_1.2fr] lg:items-end">
          <div>
            <h2
              id="discover-heading"
              className="font-display text-3xl font-semibold tracking-tight text-glitch-text sm:text-4xl md:text-5xl"
            >
              {t("landing.interests.title")}
            </h2>
            <p className="mt-5 max-w-md text-base leading-relaxed text-glitch-muted sm:text-lg">
              {t("landing.interests.body")}
            </p>
          </div>
          <p className="text-sm text-glitch-muted lg:text-right">
            {t("landing.interests.note")} {selected.length > 0
              ? ` Selected: ${selected
                  .map((id) => (interests.some((i) => i.id === id) ? t(`landingDemo.interests.${id}.label`) : undefined))
                  .join(", ")}.`
              : " Select topics below — local only."}
          </p>
        </div>

        <div
          className="mt-12 grid gap-4 sm:grid-cols-3"
          role="group"
          aria-label={t("landing.interests.label")}
        >
          {interests.map((interest) => {
            const isOn = selected.includes(interest.id);
            return (
              <button
                key={interest.id}
                type="button"
                aria-pressed={isOn}
                onClick={() => toggle(interest.id)}
                className={cn(
                  "relative min-h-[200px] overflow-hidden rounded-xl border p-5 text-left transition-all focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                  isOn
                    ? "border-glitch-accent bg-glitch-surface shadow-[inset_0_-3px_0_0_var(--glitch-accent)]"
                    : "border-glitch-border bg-[#10141a] hover:border-glitch-muted/60",
                )}
              >
                <InterestPattern
                  pattern={interest.pattern}
                  accent={interest.accent}
                />
                <div className="relative z-10 flex h-full flex-col justify-end">
                  <h3 className="font-display text-xl font-semibold text-glitch-text">
                    {t(`landingDemo.interests.${interest.id}.label`)}
                  </h3>
                  <p className="mt-2 text-sm text-glitch-muted">
                    {t(`landingDemo.interests.${interest.id}.description`)}
                  </p>
                </div>
              </button>
            );
          })}
        </div>
      </div>
    </section>
  );
}
