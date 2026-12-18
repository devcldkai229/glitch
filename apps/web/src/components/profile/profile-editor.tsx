"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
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
import { bffKeys } from "@/lib/bff/query-keys";
import { PROFILE_LOCALES, PROFILE_TIMEZONES } from "@/lib/profile/options";
import { useLocale, useSetDisplayPrefs, useT, useTimeZone } from "@/i18n/provider";
import { isLocale, isTimeZone } from "@/i18n/config";
import { IdentityApiError } from "@/lib/api/errors";
import type { ProfileVisibility } from "@/lib/profile/types";
import {
  BIO_MAX,
  normalizeHandle,
  profileEditSchema,
  type ProfileEditValues,
} from "@/lib/profile/validation";
import { useProfileStore } from "@/stores/profile-store";

export function ProfileEditor() {
  const draft = useProfileStore((s) => s.draft);
  const setIdentityDraft = useProfileStore((s) => s.setIdentityDraft);
  const discardDraft = useProfileStore((s) => s.discardDraft);
  const commitIdentity = useProfileStore((s) => s.commitIdentity);
  const saving = useProfileStore((s) => s.saving);
  const t = useT();
  const qc = useQueryClient();
  const isDirty = useProfileStore((s) => s.isDirty);
  const [discardOpen, setDiscardOpen] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);
  const uiLocale = useLocale();
  const uiTimeZone = useTimeZone();
  const { setPrefs } = useSetDisplayPrefs();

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
      // The rail and menus show the name and avatar from the shell aggregate.
      void qc.invalidateQueries({ queryKey: bffKeys.shell });
      // The account language and time zone drive the whole UI: apply them now
      // (already saved on the account, so the route only sets the cookies).
      const nextLocale = isLocale(values.locale) && values.locale !== uiLocale ? values.locale : undefined;
      const nextTz = isTimeZone(values.timezone) && values.timezone !== uiTimeZone ? values.timezone : undefined;
      if (nextLocale || nextTz) await setPrefs({ locale: nextLocale, timezone: nextTz, save: false });
    } catch (err) {
      setSaveError(
        err instanceof IdentityApiError && err.code === "handle_taken"
          ? t("profileEdit.handleTaken")
          : t("profileEdit.saveFailed"),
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
            {t("profileEdit.identity")}
          </h2>

          <div className="space-y-2">
            <Label htmlFor="displayName">{t("profileEdit.displayName")}</Label>
            <Input
              id="displayName"
              aria-invalid={!!errors.displayName}
              {...register("displayName")}
            />
            {errors.displayName ? (
              <p className="text-sm text-destructive" role="alert">
                {t(errors.displayName.message ?? "")}
              </p>
            ) : null}
          </div>

          <div className="space-y-2">
            <Label htmlFor="handle">{t("profileEdit.username")}</Label>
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
              {t("profileEdit.usernameHint")}
            </p>
            {errors.handle ? (
              <p className="text-sm text-destructive" role="alert">
                {t(errors.handle.message ?? "")}
              </p>
            ) : null}
          </div>

          <div className="space-y-2">
            <div className="flex items-center justify-between gap-2">
              <Label htmlFor="bio">{t("profileEdit.bio")}</Label>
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
                {t(errors.bio.message ?? "")}
              </p>
            ) : null}
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="locale">{t("profileEdit.language")}</Label>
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
              <Label htmlFor="timezone">{t("profileEdit.timezone")}</Label>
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
              {t("profileEdit.visibility")}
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
                  {t(`profileSettings.visibility.${v}`)}
                </label>
              ))}
            </div>
            <p className="text-xs text-glitch-muted">
              {t("profileEdit.visibilityHint")}
            </p>
          </fieldset>
        </section>

        <section className="space-y-4 rounded-xl border border-glitch-border bg-glitch-surface/30 p-4 sm:p-5">
          <h2 className="font-display text-lg font-semibold text-glitch-text">
            {t("profileEdit.avatar")}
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
            {saving ? t("profileEdit.saving") : t("profileEdit.save")}
          </Button>
          <Button
            type="button"
            variant="outline"
            onClick={onCancel}
            disabled={saving}
          >
            {t("profileEdit.cancel")}
          </Button>
        </div>
      </form>

      <aside className="h-fit space-y-3 rounded-xl border border-glitch-border bg-glitch-surface/20 p-4 lg:sticky lg:top-4">
        <p className="text-xs font-medium uppercase tracking-wide text-glitch-muted">
          {t("profileEdit.preview")}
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
              {displayName || t("profileEdit.previewName")}
            </p>
            <p className="font-mono text-xs text-glitch-accent">
              @{normalizeHandle(handle || "") || t("profileEdit.previewHandle")}
            </p>
          </div>
        </div>
        <p className="whitespace-pre-wrap text-sm text-glitch-muted">
          {bio || t("profileEdit.previewBio")}
        </p>
        <p className="text-xs text-glitch-muted">
          {t("profileEdit.visibilityLine", { value: t(`profileSettings.visibility.${visibility}`) })}
        </p>
      </aside>

      <Dialog open={discardOpen} onOpenChange={setDiscardOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("profileEdit.discardTitle")}</DialogTitle>
            <DialogDescription>
              {t("profileEdit.discardBody")}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDiscardOpen(false)}>
              {t("profileEdit.keepEditing")}
            </Button>
            <Button
              variant="destructive"
              onClick={() => {
                discardDraft();
                reset();
                setDiscardOpen(false);
              }}
            >
              {t("profileEdit.discard")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
