"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useReducedMotion } from "motion/react";
import { useMemo } from "react";
import { useForm } from "react-hook-form";

import { AvatarUploader } from "@/components/onboarding/avatar-uploader";
import { DiceBearAvatarPicker } from "@/components/onboarding/dicebear-avatar-picker";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { TypewriterEffectSmooth } from "@/components/ui/typewriter-effect";
import { defaultDicebearAvatar, dicebearPreviewUrl } from "@/lib/dicebear";
import {
  identityStepSchema,
  normalizeUsername,
  type IdentityStepValues,
} from "@/lib/validations/onboarding";
import { useOnboardingStore } from "@/stores/onboarding-store";

export function IdentityStep() {
  const reduced = useReducedMotion();
  const {
    displayName,
    username,
    avatar,
    setDisplayName,
    setUsername,
    setAvatar,
    setStep,
  } = useOnboardingStore();

  const {
    register,
    handleSubmit,
    setValue,
    formState: { errors },
  } = useForm<IdentityStepValues>({
    resolver: zodResolver(identityStepSchema),
    defaultValues: { displayName, username },
  });

  const handlePreview = displayName.trim() || "Your name";
  const handleAt = useMemo(() => {
    const n = normalizeUsername(username || "");
    return n ? `@${n}` : "@your_username";
  }, [username]);

  const selectedDiceSeed =
    avatar.type === "dicebear" ? avatar.seed : null;

  const onContinue = handleSubmit((values) => {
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
        <h1 className="sr-only">What should we call you?</h1>
        {reduced ? (
          <p className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl md:text-4xl">
            What should we call you?
          </p>
        ) : (
          <TypewriterEffectSmooth
            words={typewriterWords}
            className="justify-start"
            cursorClassName="bg-glitch-accent"
          />
        )}
        <p className="mt-3 max-w-xl text-sm leading-relaxed text-glitch-muted sm:text-base">
          Give your profile a name and a face. You can always change them later.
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
              Display name
            </Label>
            <Input
              id="displayName"
              autoComplete="nickname"
              placeholder="What should we call you?"
              aria-invalid={!!errors.displayName}
              className="h-11 border-glitch-border bg-glitch-surface text-glitch-text"
              {...register("displayName", {
                onChange: (e) => setDisplayName(e.target.value),
              })}
            />
            <p className="text-xs text-glitch-muted">
              This is how others will see your name in GLITCH.
            </p>
            {errors.displayName && (
              <p className="text-sm text-destructive" role="alert">
                {errors.displayName.message}
              </p>
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="username" className="text-glitch-text">
              Username
            </Label>
            <Input
              id="username"
              autoComplete="username"
              placeholder="your_username"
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
              Your unique handle across GLITCH. Availability is checked when
              Cognito is wired — not in this preview.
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
          Continue →
        </Button>
      </div>
    </form>
  );
}
