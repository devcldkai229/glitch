"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";

import { AvatarEditor } from "@/components/profile/avatar-editor";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  PROFILE_LOCALES,
  PROFILE_TIMEZONES,
} from "@/data/profile/fixtures";
import type { ProfileVisibility } from "@/data/profile/types";
import {
  BIO_MAX,
  normalizeHandle,
  profileEditSchema,
  type ProfileEditValues,
  visibilityLabel,
} from "@/lib/profile/validation";
import { useProfileDemoStore } from "@/stores/profile-demo-store";

export function ProfileEditor() {
  const draft = useProfileDemoStore((s) => s.draft);
  const setIdentityDraft = useProfileDemoStore((s) => s.setIdentityDraft);
  const discardDraft = useProfileDemoStore((s) => s.discardDraft);
  const commitIdentity = useProfileDemoStore((s) => s.commitIdentity);
  const saving = useProfileDemoStore((s) => s.saving);
  const isDirty = useProfileDemoStore((s) => s.isDirty);
  const [discardOpen, setDiscardOpen] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);

  const {
    register,
    handleSubmit,
    watch,
    setValue,
    reset,
    formState: { errors },
  } = useForm<ProfileEditValues>({
    resolver: zodResolver(profileEditSchema),
    defaultValues: {
      displayName: draft.identity.displayName,
      handle: draft.identity.handle,
      bio: draft.identity.bio,
      locale: draft.identity.locale as "en" | "vi",
      timezone: draft.identity.timezone,
      visibility: draft.identity.visibility,
    },
  });

  useEffect(() => {
    reset({
      displayName: draft.identity.displayName,
      handle: draft.identity.handle,
      bio: draft.identity.bio,
      locale: draft.identity.locale as "en" | "vi",
      timezone: draft.identity.timezone,
      visibility: draft.identity.visibility,
    });
  }, [draft.identity, reset]);

  const bio = watch("bio") ?? "";
  const displayName = watch("displayName");
  const handle = watch("handle");
  const visibility = watch("visibility");

  async function onSave(values: ProfileEditValues) {
    setSaveError(null);
    setIdentityDraft({
      displayName: values.displayName.trim(),
      handle: normalizeHandle(values.handle),
      bio: values.bio,
      locale: values.locale,
      timezone: values.timezone,
      visibility: values.visibility as ProfileVisibility,
    });
    try {
      await commitIdentity();
    } catch (err) {
      setSaveError(
        err instanceof Error ? err.message : "Could not save profile preview",
      );
    }
  }

  function onCancel() {
    if (isDirty()) {
      setDiscardOpen(true);
      return;
    }
    discardDraft();
    reset();
  }

  return (
    <div className="grid gap-8 pb-10 lg:grid-cols-[minmax(0,1fr)_minmax(16rem,20rem)]">
      <form
        className="space-y-6"
        onSubmit={handleSubmit(onSave)}
        noValidate
      >
        <section className="space-y-4 rounded-xl border border-glitch-border bg-glitch-surface/30 p-4 sm:p-5">
          <h2 className="font-display text-lg font-semibold text-glitch-text">
            Identity
          </h2>

          <div className="space-y-2">
            <Label htmlFor="displayName">Display name</Label>
            <Input
              id="displayName"
              aria-invalid={!!errors.displayName}
              {...register("displayName")}
            />
            {errors.displayName ? (
              <p className="text-sm text-destructive" role="alert">
                {errors.displayName.message}
              </p>
            ) : null}
          </div>

          <div className="space-y-2">
            <Label htmlFor="handle">Username</Label>
            <div className="relative">
              <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-glitch-muted">
                @
              </span>
              <Input
                id="handle"
                className="pl-7 font-mono"
                aria-invalid={!!errors.handle}
                {...register("handle", {
                  onBlur: (e) => {
                    const n = normalizeHandle(e.target.value);
                    setValue("handle", n, { shouldValidate: true });
                  },
                })}
              />
            </div>
            <p className="text-xs text-glitch-muted">
              Format is checked locally. Unique availability is confirmed by the
              server when you connect a real account.
            </p>
            {errors.handle ? (
              <p className="text-sm text-destructive" role="alert">
                {errors.handle.message}
              </p>
            ) : null}
          </div>

          <div className="space-y-2">
            <div className="flex items-center justify-between gap-2">
              <Label htmlFor="bio">Bio</Label>
              <span className="text-xs text-glitch-muted">
                {bio.length}/{BIO_MAX}
              </span>
            </div>
            <textarea
              id="bio"
              rows={4}
              className="w-full rounded-lg border border-input bg-transparent px-3 py-2 text-sm text-glitch-text outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50"
              aria-invalid={!!errors.bio}
              {...register("bio")}
            />
            {errors.bio ? (
              <p className="text-sm text-destructive" role="alert">
                {errors.bio.message}
              </p>
            ) : null}
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="locale">Language</Label>
              <select
                id="locale"
                className="h-8 w-full rounded-lg border border-input bg-glitch-bg px-2 text-sm text-glitch-text"
                {...register("locale")}
              >
                {PROFILE_LOCALES.map((l) => (
                  <option key={l.value} value={l.value}>
                    {l.label}
                  </option>
                ))}
              </select>
            </div>
            <div className="space-y-2">
              <Label htmlFor="timezone">Timezone</Label>
              <select
                id="timezone"
                className="h-8 w-full rounded-lg border border-input bg-glitch-bg px-2 text-sm text-glitch-text"
                {...register("timezone")}
              >
                {PROFILE_TIMEZONES.map((tz) => (
                  <option key={tz} value={tz}>
                    {tz}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <fieldset className="space-y-2">
            <legend className="text-sm font-medium text-glitch-text">
              Profile visibility
            </legend>
            <div className="flex flex-wrap gap-2">
              {(["PUBLIC", "PRIVATE", "UNLISTED"] as const).map((v) => (
                <label
                  key={v}
                  className="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-glitch-border px-3 py-2 text-sm has-[:checked]:border-glitch-accent has-[:checked]:bg-glitch-accent/10"
                >
                  <input
                    type="radio"
                    value={v}
                    className="accent-[var(--glitch-accent)]"
                    {...register("visibility")}
                  />
                  {visibilityLabel(v)}
                </label>
              ))}
            </div>
            <p className="text-xs text-glitch-muted">
              Local preview only — Identity PATCH /me does not accept
              profile_visibility yet, so this value is not sent to the mock API.
            </p>
          </fieldset>
        </section>

        <section className="space-y-4 rounded-xl border border-glitch-border bg-glitch-surface/30 p-4 sm:p-5">
          <h2 className="font-display text-lg font-semibold text-glitch-text">
            Avatar
          </h2>
          <AvatarEditor />
        </section>

        {saveError ? (
          <p className="text-sm text-destructive" role="alert">
            {saveError}
          </p>
        ) : null}

        <div className="flex flex-wrap gap-2">
          <Button type="submit" disabled={saving}>
            {saving ? "Saving…" : "Save changes"}
          </Button>
          <Button
            type="button"
            variant="outline"
            onClick={onCancel}
            disabled={saving}
          >
            Cancel
          </Button>
        </div>
      </form>

      <aside className="h-fit space-y-3 rounded-xl border border-glitch-border bg-glitch-surface/20 p-4 lg:sticky lg:top-4">
        <p className="text-xs font-medium uppercase tracking-wide text-glitch-muted">
          Live preview
        </p>
        <div className="flex items-center gap-3">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={draft.identity.avatar.previewUrl}
            alt=""
            className="size-14 rounded-full object-cover ring-1 ring-glitch-border"
          />
          <div>
            <p className="font-display font-semibold text-glitch-text">
              {displayName || "Display name"}
            </p>
            <p className="font-mono text-xs text-glitch-accent">
              @{normalizeHandle(handle || "") || "username"}
            </p>
          </div>
        </div>
        <p className="whitespace-pre-wrap text-sm text-glitch-muted">
          {bio || "Your bio appears here."}
        </p>
        <p className="text-xs text-glitch-muted">
          Visibility: {visibilityLabel(visibility)}
        </p>
      </aside>

      <Dialog open={discardOpen} onOpenChange={setDiscardOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Discard changes?</DialogTitle>
            <DialogDescription>
              Unsaved edits will be lost. This only affects the local preview.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDiscardOpen(false)}>
              Keep editing
            </Button>
            <Button
              variant="destructive"
              onClick={() => {
                discardDraft();
                reset();
                setDiscardOpen(false);
              }}
            >
              Discard
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
