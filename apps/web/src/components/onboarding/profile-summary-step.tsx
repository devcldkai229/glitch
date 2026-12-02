"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

import { GlitchProfileCometCard } from "@/components/onboarding/glitch-profile-comet-card";
import { Button } from "@/components/ui/button";
import { normalizeApiError } from "@/lib/api/errors";
import { runCompleteOnboarding } from "@/lib/onboarding/complete";
import { useAuthPreviewStore } from "@/stores/auth-preview-store";
import { useOnboardingStore } from "@/stores/onboarding-store";
import { useT } from "@/i18n/provider";

export function ProfileSummaryStep() {
  const t = useT();
  const router = useRouter();
  const previewEmail = useAuthPreviewStore((s) => s.previewEmail);
  const {
    displayName,
    username,
    avatar,
    selectedTopicKeys,
    setStep,
  } = useOnboardingStore();
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const onGo = async () => {
    if (submitting) return;
    setError(null);
    setSubmitting(true);
    try {
      await runCompleteOnboarding({
        displayName,
        username,
        avatar,
        topicKeys: selectedTopicKeys,
      });
      router.push("/onboarding/complete");
    } catch (err) {
      const apiErr = normalizeApiError(err);
      if (apiErr.code === "handle_taken") {
        setError(t("onboarding.summaryHandleTaken"));
      } else if (apiErr.code === "unknown_topic") {
        setError(t("onboarding.summaryBadTopics"));
      } else if (apiErr.status === 401 || apiErr.message.includes("Session")) {
        setError(t("onboarding.summarySession"));
      } else {
        setError(apiErr.message || t("onboarding.summaryFailed"));
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="space-y-8">
      <div>
        <h1 className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl md:text-4xl">
          {t("onboarding.summaryTitle")}
        </h1>
        <p className="mt-3 max-w-xl text-sm leading-relaxed text-glitch-muted sm:text-base">
          Your profile is ready to take shape. Here&apos;s a first look at your
          GLITCH identity.
        </p>
      </div>

      <GlitchProfileCometCard
        displayName={displayName}
        username={username}
        avatar={avatar}
        email={previewEmail}
        selectedTopicKeys={selectedTopicKeys}
      />

      {error && (
        <p className="text-sm text-destructive" role="alert">
          {error}
        </p>
      )}

      <div className="flex flex-wrap items-end justify-between gap-4 pt-4">
        <div className="flex flex-wrap gap-3">
          <Button
            type="button"
            variant="outline"
            className="h-11"
            disabled={submitting}
            onClick={() => setStep(2, -1)}
          >
            {t("onboarding.back2")}
          </Button>
          <button
            type="button"
            disabled={submitting}
            onClick={() => setStep(1, -1)}
            className="text-sm text-glitch-muted underline-offset-4 hover:text-glitch-text hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent disabled:opacity-50"
          >
            {t("onboarding.editDetails")}
          </button>
        </div>

        <Button
          type="button"
          className="group h-11 px-5"
          disabled={submitting}
          onClick={onGo}
        >
          {submitting ? t("onboarding.saving") : "Go"}
          {!submitting && (
            <span
              className="ml-1 inline-block transition-transform group-hover:translate-x-0.5"
              aria-hidden
            >
              →
            </span>
          )}
        </Button>
      </div>
    </div>
  );
}
