"use client";

import { useRouter } from "next/navigation";

import { GlitchProfileCometCard } from "@/components/onboarding/glitch-profile-comet-card";
import { Button } from "@/components/ui/button";
import { useAuthPreviewStore } from "@/stores/auth-preview-store";
import { useOnboardingStore } from "@/stores/onboarding-store";

export function ProfileSummaryStep() {
  const router = useRouter();
  const previewEmail = useAuthPreviewStore((s) => s.previewEmail);
  const {
    displayName,
    username,
    avatar,
    selectedTopicKeys,
    setStep,
  } = useOnboardingStore();

  return (
    <div className="space-y-8">
      <div>
        <h1 className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl md:text-4xl">
          This looks like you.
        </h1>
        <p className="mt-3 max-w-xl text-sm leading-relaxed text-glitch-muted sm:text-base">
          Your profile is ready to take shape. Here&apos;s a first look at your
          GLITCH identity.
        </p>
        <p className="mt-2 text-xs text-glitch-muted/80">
          Frontend preview — nothing has been saved to a server.
        </p>
      </div>

      <GlitchProfileCometCard
        displayName={displayName}
        username={username}
        avatar={avatar}
        email={previewEmail}
        selectedTopicKeys={selectedTopicKeys}
      />

      <div className="flex flex-wrap items-end justify-between gap-4 pt-4">
        <div className="flex flex-wrap gap-3">
          <Button
            type="button"
            variant="outline"
            className="h-11"
            onClick={() => setStep(2, -1)}
          >
            Back
          </Button>
          <button
            type="button"
            onClick={() => setStep(1, -1)}
            className="text-sm text-glitch-muted underline-offset-4 hover:text-glitch-text hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
          >
            Edit details
          </button>
        </div>

        <Button
          type="button"
          className="group h-11 px-5"
          onClick={() => router.push("/onboarding/complete")}
        >
          Go
          <span
            className="ml-1 inline-block transition-transform group-hover:translate-x-0.5"
            aria-hidden
          >
            →
          </span>
        </Button>
      </div>
    </div>
  );
}
