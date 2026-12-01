"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useReducedMotion } from "motion/react";
import { useAppSession } from "@/hooks/use-app-session";
import { useEffect, useMemo, useState } from "react";
import { useForm } from "react-hook-form";

import { AvatarUploader } from "@/components/onboarding/avatar-uploader";
import { DiceBearAvatarPicker } from "@/components/onboarding/dicebear-avatar-picker";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { TypewriterEffectSmooth } from "@/components/ui/typewriter-effect";
import { checkHandleAvailability } from "@/lib/api/identity";
import { defaultDicebearAvatar, dicebearPreviewUrl } from "@/lib/dicebear";
import {
  identityStepSchema,
  normalizeUsername,
  type IdentityStepValues,
} from "@/lib/validations/onboarding";
import { useOnboardingStore } from "@/stores/onboarding-store";
import { sessionCredential } from "@/lib/bff/session-shape";
import { useT } from "@/i18n/provider";

export function IdentityStep() {
  const t = useT();
  const reduced = useReducedMotion();
  const { data: session } = useAppSession();
  const {
    displayName,
    username,
    avatar,
    setDisplayName,
    setUsername,
    setAvatar,
    setStep,
  } = useOnboardingStore();
  const [handleStatus, setHandleStatus] = useState<
    "idle" | "checking" | "available" | "taken" | "error"
  >("idle");

  const {
    register,
    handleSubmit,
    setValue,
    setError,
    clearErrors,
    formState: { errors },
  } = useForm<IdentityStepValues>({
    resolver: zodResolver(identityStepSchema),
    defaultValues: { displayName, username },
  });

  const handlePreview = displayName.trim() || t("onboarding.yourName");
  const normalizedHandle = useMemo(
    () => normalizeUsername(username || ""),
    [username],
  );
  const handleAt = normalizedHandle ? `@${normalizedHandle}` : "@your_username";
  const canCheckHandle =
    normalizedHandle.length >= 3 && Boolean(sessionCredential(session));
  const effectiveHandleStatus = canCheckHandle ? handleStatus : "idle";

  useEffect(() => {
    if (!canCheckHandle) return;
    let cancelled = false;
    const timer = window.setTimeout(() => {
      if (cancelled) return;
      setHandleStatus("checking");
      void checkHandleAvailability(sessionCredential(session)!, normalizedHandle)
        .then((res) => {
          if (cancelled) return;
          if (res.available) {
            setHandleStatus("available");
            clearErrors("username");
          } else {
            setHandleStatus("taken");
            setError("username", { message: t("onboarding.usernameTaken") });
          }
        })
        .catch(() => {
          if (!cancelled) setHandleStatus("error");
        });
    }, 400);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [
    t,
    canCheckHandle,
    normalizedHandle,
    session,
    setError,
    clearErrors,
  ]);

  const selectedDiceSeed =
    avatar.type === "dicebear" ? avatar.seed : null;

  const onContinue = handleSubmit((values) => {
    if (effectiveHandleStatus === "taken") return;
    setDisplayName(values.displayName.trim());
    setUsername(normalizeUsername(values.username));
    setStep(2, 1);
  });

  const typewriterWords = [
    { text: "What" },
    { text: "should" },
    { text: "we" },
    { text: "call" },
    { text: "you?", className: "text-glitch-accent" },
  ];

  return (
    <form onSubmit={onContinue} className="space-y-8" noValidate>
      <div>
        <h1 className="sr-only">{t("onboarding.identityTitle")}</h1>
        {reduced ? (
          <p className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl md:text-4xl">
            {t("onboarding.identityTitle")}
          </p>
        ) : (
          <TypewriterEffectSmooth
            words={typewriterWords}
            className="justify-start"
            cursorClassName="bg-glitch-accent"
          />
        )}
        <p className="mt-3 max-w-xl text-sm leading-relaxed text-glitch-muted sm:text-base">
          {t("onboarding.identitySubtitle")}
        </p>
      </div>

      <div className="grid gap-10 lg:grid-cols-2">
        {/* Avatar column */}
        <div className="space-y-6">
          <div className="flex flex-col items-center gap-4">
            <div className="relative size-32 overflow-hidden rounded-full border-2 border-glitch-border sm:size-40">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={avatar.previewUrl}
                alt=""
                className="size-full object-cover"
              />
            </div>
            <div className="text-center">
              <p className="font-display text-lg font-medium text-glitch-text">
                {handlePreview}
              </p>
              <p className="font-mono text-sm text-glitch-muted">{handleAt}</p>
            </div>
          </div>

          <AvatarUploader
            hasUpload={avatar.type === "upload"}
            onFile={(file, previewUrl) =>
              setAvatar({ type: "upload", previewUrl, file })
            }
            onClear={() => setAvatar(defaultDicebearAvatar())}
          />

          <DiceBearAvatarPicker
            selectedSeed={selectedDiceSeed}
            onSelect={(seed, previewUrl) =>
              setAvatar({
                type: "dicebear",
                style: "critters",
                seed,
                previewUrl: previewUrl || dicebearPreviewUrl(seed),
              })
            }
          />
        </div>

        {/* Fields column */}
        <div className="space-y-5">
          <div className="space-y-2">
            <Label htmlFor="displayName" className="text-glitch-text">
              {t("onboarding.displayName")}
            </Label>
            <Input
              id="displayName"
              autoComplete="nickname"
              placeholder={t("onboarding.identityTitle")}
              aria-invalid={!!errors.displayName}
              className="h-11 border-glitch-border bg-glitch-surface text-glitch-text"
              {...register("displayName", {
                onChange: (e) => setDisplayName(e.target.value),
              })}
            />
            <p className="text-xs text-glitch-muted">
              {t("onboarding.displayNameHint")}
            </p>
            {errors.displayName && (
              <p className="text-sm text-destructive" role="alert">
                {errors.displayName.message}
              </p>
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="username" className="text-glitch-text">
              {t("onboarding.username")}
            </Label>
            <Input
              id="username"
              autoComplete="username"
              placeholder={t("onboarding.usernamePlaceholder")}
              aria-invalid={!!errors.username}
              className="h-11 border-glitch-border bg-glitch-surface font-mono text-glitch-text"
              {...register("username", {
                onChange: (e) => {
                  const v = e.target.value.replace(/[^a-zA-Z0-9_]/g, "");
                  setValue("username", v, { shouldValidate: true });
                  setUsername(v);
                },
              })}
            />
            <p className="font-mono text-sm text-glitch-accent">{handleAt}</p>
            <p className="text-xs text-glitch-muted">
              {t("onboarding.usernameHint")} {effectiveHandleStatus === "checking"
                ? " Checking availability…"
                : effectiveHandleStatus === "available"
                  ? " Available."
                  : effectiveHandleStatus === "error"
                    ? " Could not check availability — you can still continue."
                    : ""}
            </p>
            {errors.username && (
              <p className="text-sm text-destructive" role="alert">
                {errors.username.message}
              </p>
            )}
          </div>
        </div>
      </div>

      <div className="flex justify-end pt-2">
        <Button type="submit" className="h-11 px-6">
          {t("onboarding.continue")}
        </Button>
      </div>
    </form>
  );
}
