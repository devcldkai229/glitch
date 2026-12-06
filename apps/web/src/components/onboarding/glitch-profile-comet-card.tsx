"use client";

import { useReducedMotion } from "motion/react";

import { CometCard } from "@/components/ui/comet-card";
import { maskEmail } from "@/stores/auth-preview-store";
import { type SelectedAvatar, type TopicKey } from "@/stores/onboarding-store";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

export function GlitchProfileCometCard({
  displayName,
  username,
  avatar,
  email,
  selectedTopicKeys,
}: {
  displayName: string;
  username: string;
  avatar: SelectedAvatar;
  email: string | null;
  selectedTopicKeys: TopicKey[];
}) {
  const t = useT();
  const reduced = useReducedMotion();

  const body = (
    <div
      className={cn(
        "relative w-full max-w-sm overflow-hidden rounded-2xl border border-glitch-border bg-glitch-surface p-6",
        "bg-[linear-gradient(160deg,rgba(126,182,255,0.08)_0%,transparent_40%,rgba(20,24,31,1)_100%)]",
      )}
    >
      <p className="text-[10px] font-medium tracking-[0.2em] text-glitch-accent/80">
        {t("onboarding.cardEyebrow")}
      </p>

      <div className="mt-5 flex items-center gap-4">
        <div className="size-16 shrink-0 overflow-hidden rounded-full border border-glitch-border sm:size-20">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={avatar.previewUrl}
            alt=""
            className="size-full object-cover"
          />
        </div>
        <div className="min-w-0">
          <p className="truncate font-display text-xl font-semibold text-glitch-text">
            {displayName || t("onboarding.yourName")}
          </p>
          <p className="truncate font-mono text-sm text-glitch-muted">
            @{username || "username"}
          </p>
          {email && (
            <p className="mt-1 truncate text-xs text-glitch-muted/80">
              {maskEmail(email)}
            </p>
          )}
        </div>
      </div>

      <div className="mt-6">
        <p className="text-xs font-medium text-glitch-muted">{t("onboarding.cardInterests")}</p>
        {selectedTopicKeys.length === 0 ? (
          <p className="mt-2 text-sm text-glitch-text/80">{t("onboarding.cardExploring")}</p>
        ) : (
          <ul className="mt-2 flex flex-wrap gap-2">
            {selectedTopicKeys.map((key) => (
              <li
                key={key}
                className="rounded-full border border-glitch-border bg-glitch-bg/60 px-3 py-1 text-xs text-glitch-text"
              >
                {t(`topics.labels.${key}`)}
              </li>
            ))}
          </ul>
        )}
      </div>

      <p className="mt-8 text-sm text-glitch-muted italic">
        {t("onboarding.cardStarts")}
      </p>
    </div>
  );

  if (reduced) {
    return <div className="mx-auto w-full max-w-sm">{body}</div>;
  }

  return (
    <CometCard
      rotateDepth={10}
      translateDepth={12}
      className="mx-auto w-full max-w-sm"
    >
      {body}
    </CometCard>
  );
}
