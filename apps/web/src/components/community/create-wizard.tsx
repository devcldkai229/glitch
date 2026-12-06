"use client";

import Image from "next/image";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, ArrowRight, Check } from "lucide-react";

import { StatusBadge } from "@/components/community/status-badge";
import { OwnedCommunityQuotaHint } from "@/components/subscription/entitlement-hint";
import { Button, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type {
  CommunityVisibility,
  CreateCommunityDraft,
  JoinPolicy,
} from "@/data/community/types";
import {
  newIdempotencyKey,
  useCommunityAccessToken,
} from "@/hooks/use-community-access-token";
import { IdentityApiError } from "@/lib/api/errors";
import { getCommunityClient } from "@/lib/community/community-client";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { createCommunityBodyFromDraft } from "@/lib/community/mappers";
import { communityQueryKeys } from "@/lib/community/query-keys";
import {
  isValidCommunitySlug,
  normalizeCommunitySlug,
  slugFromName,
} from "@/lib/community/slug";
import { cn } from "@/lib/utils";
import { useCommunityPreviewStore } from "@/stores/community-preview-store";
import { useT } from "@/i18n/provider";
import { quotaMessage } from "@/lib/messaging/quota";

const STEPS = ["Identity", "Access", "Review"] as const;

export function CreateWizard() {
  const router = useRouter();
  const live = isCommunityLive();
  const { accessToken, status: authStatus } = useCommunityAccessToken();
  const queryClient = useQueryClient();
  const createCommunityLocal = useCommunityPreviewStore((s) => s.createCommunity);
  const [step, setStep] = useState(0);
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [slugTouched, setSlugTouched] = useState(false);
  const [description, setDescription] = useState("");
  const [visibility, setVisibility] = useState<CommunityVisibility>("PUBLIC");
  const [joinPolicy, setJoinPolicy] = useState<JoinPolicy>("OPEN");
  const [coverPreview, setCoverPreview] = useState<string | null>(null);
  const [iconPreview, setIconPreview] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [quotaHit, setQuotaHit] = useState(false);
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [slugHint, setSlugHint] = useState<string | null>(null);

  const effectiveSlug = slugTouched ? normalizeCommunitySlug(slug) : slugFromName(name);

  const draft: CreateCommunityDraft = useMemo(
    () => ({
      name,
      slug: effectiveSlug,
      description,
      visibility,
      joinPolicy,
      coverPreview,
      iconPreview,
    }),
    [name, effectiveSlug, description, visibility, joinPolicy, coverPreview, iconPreview],
  );

  function onNameChange(value: string) {
    setName(value);
    if (!slugTouched) setSlug(slugFromName(value));
  }

  function readFile(file: File | undefined, setter: (url: string | null) => void) {
    if (!file) return;
    if (!file.type.startsWith("image/")) {
      setError("Choose an image file for local preview.");
      return;
    }
    const url = URL.createObjectURL(file);
    setter(url);
    setError(null);
  }

  async function next() {
    setError(null);
    setSlugHint(null);
    if (step === 0) {
      if (!name.trim()) {
        setError("Name is required.");
        return;
      }
      if (!isValidCommunitySlug(effectiveSlug)) {
        setError("Slug must be 2–48 lowercase letters, numbers, and hyphens.");
        return;
      }
      if (live) {
        if (!accessToken) {
          setError("Sign in to check slug availability.");
          return;
        }
        setBusy(true);
        try {
          const avail = await getCommunityClient().checkSlug(
            accessToken,
            effectiveSlug,
          );
          if (!avail.available) {
            setError(`Slug "${avail.normalized}" is not available.`);
            return;
          }
          setSlugHint(`Slug "${avail.normalized}" is available.`);
        } catch (err) {
          const e = err instanceof IdentityApiError ? err : null;
          setError(e?.message ?? "Slug check failed.");
          return;
        } finally {
          setBusy(false);
        }
      }
    }
    setStep((s) => Math.min(s + 1, STEPS.length - 1));
  }

  async function submit() {
    setError(null);
    if (!live) {
      const result = createCommunityLocal(draft);
      if (!result.ok || !result.community) {
        setError(result.message);
        return;
      }
      router.push(`/app/communities/${result.community.slug}/workspace`);
      return;
    }
    if (!accessToken) {
      setError("Sign in to create a community.");
      return;
    }
    setBusy(true);
    try {
      const created = await getCommunityClient().createCommunity(
        accessToken,
        createCommunityBodyFromDraft(draft),
        newIdempotencyKey(),
      );
      void queryClient.invalidateQueries({ queryKey: communityQueryKeys.all });
      router.push(`/app/communities/${created.slug}/workspace`);
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      if (e?.code === "QUOTA_EXCEEDED") {
        setQuotaHit(true);
        setError(quotaMessage(t, e));
      } else {
        setError(e?.status === 503 ? t("quota.unavailable") : (e?.message ?? t("common.somethingWrong")));
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto w-full max-w-2xl px-4 py-8 sm:px-6">
      <Link
        href="/app/discover/communities"
        className="mb-6 inline-flex items-center gap-1.5 text-xs text-glitch-muted hover:text-glitch-text"
      >
        <ArrowLeft className="size-3.5" aria-hidden />
        Back to Discover
      </Link>

      <h1 className="font-display text-2xl font-semibold text-glitch-text sm:text-3xl">
        Create a community
      </h1>
      <p className="mt-2 text-sm text-glitch-muted">
        {live
          ? "Creates via Community Service (#1). Cover/icon stay local until upload (#5)."
          : "Preview only — nothing is uploaded or saved to Community Service."}
      </p>
      {live && authStatus === "unauthenticated" ? (
        <p className="mt-2 text-sm text-amber-200/90" role="status">
          Sign in to create a live community.
        </p>
      ) : null}

      <ol className="mt-8 flex gap-2">
        {STEPS.map((label, i) => (
          <li
            key={label}
            className={cn(
              "flex-1 rounded-lg px-2 py-2 text-center text-xs font-medium ring-1",
              i === step
                ? "bg-glitch-accent/15 text-glitch-accent ring-glitch-accent/40"
                : i < step
                  ? "bg-glitch-surface text-glitch-text ring-glitch-border"
                  : "text-glitch-muted ring-glitch-border/60",
            )}
          >
            {i < step ? <Check className="mx-auto size-3.5" aria-hidden /> : null}
            {label}
          </li>
        ))}
      </ol>

      <div className="mt-8 space-y-5">
        {step === 0 ? (
          <>
            <Field label="Name">
              <Input
                value={name}
                onChange={(e) => onNameChange(e.target.value)}
                placeholder="Signal Lab"
                className="border-glitch-border bg-glitch-surface/60"
              />
            </Field>
            <Field
              label="Slug"
              hint={
                live
                  ? "Checked against Community #2 when you continue."
                  : "Local format check only — not a global availability claim."
              }
            >
              <Input
                value={slugTouched ? slug : effectiveSlug}
                onChange={(e) => {
                  setSlugTouched(true);
                  setSlug(e.target.value);
                  setSlugHint(null);
                }}
                placeholder="signal-lab"
                className="border-glitch-border bg-glitch-surface/60"
              />
            </Field>
            {slugHint ? (
              <p className="text-xs text-emerald-300/90" role="status">
                {slugHint}
              </p>
            ) : null}
            <Field label="Description">
              <textarea
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                rows={3}
                className="w-full rounded-lg border border-glitch-border bg-glitch-surface/60 px-3 py-2 text-sm text-glitch-text outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
                placeholder="What is this corner of GLITCH about?"
              />
            </Field>
            {/* Icon/cover are not uploaded to Community yet: preview-only, hidden in live mode. */}
            {!live ? (
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label="Icon (preview)">
                <input
                  type="file"
                  accept="image/*"
                  className="block w-full text-xs text-glitch-muted file:mr-2 file:rounded-md file:border-0 file:bg-glitch-surface file:px-2 file:py-1.5 file:text-glitch-text"
                  onChange={(e) => readFile(e.target.files?.[0], setIconPreview)}
                />
                {iconPreview ? (
                  <div className="relative mt-2 size-14 overflow-hidden rounded-xl ring-1 ring-glitch-border">
                    <Image src={iconPreview} alt="" fill className="object-cover" unoptimized />
                  </div>
                ) : null}
              </Field>
              <Field label="Cover (preview)">
                <input
                  type="file"
                  accept="image/*"
                  className="block w-full text-xs text-glitch-muted file:mr-2 file:rounded-md file:border-0 file:bg-glitch-surface file:px-2 file:py-1.5 file:text-glitch-text"
                  onChange={(e) => readFile(e.target.files?.[0], setCoverPreview)}
                />
                {coverPreview ? (
                  <div className="relative mt-2 aspect-video overflow-hidden rounded-lg ring-1 ring-glitch-border">
                    <Image src={coverPreview} alt="" fill className="object-cover" unoptimized />
                  </div>
                ) : null}
              </Field>
            </div>
            ) : null}
          </>
        ) : null}

        {step === 1 ? (
          <>
            <Field label="Visibility">
              <div className="grid gap-2 sm:grid-cols-2">
                {(
                  [
                    ["PUBLIC", "Listed in discovery; preview may show public channels."],
                    ["PRIVATE", "Hidden from public discovery lists; invite or membership required."],
                  ] as const
                ).map(([value, help]) => (
                  <Choice
                    key={value}
                    selected={visibility === value}
                    title={value}
                    help={help}
                    onClick={() => setVisibility(value)}
                  />
                ))}
              </div>
            </Field>
            <Field label="Join policy">
              <div className="grid gap-2">
                {(
                  [
                    ["OPEN", "Anyone can join immediately (preview ACTIVE)."],
                    ["APPROVAL", "Join creates a PENDING request for hosts."],
                    ["INVITE_ONLY", "No direct join — invite link required."],
                  ] as const
                ).map(([value, help]) => (
                  <Choice
                    key={value}
                    selected={joinPolicy === value}
                    title={value.replaceAll("_", " ")}
                    help={help}
                    onClick={() => setJoinPolicy(value)}
                  />
                ))}
              </div>
            </Field>
            <p className="text-xs text-glitch-muted">
              Visibility and join policy are separate. A PUBLIC community can still require invites.
            </p>
          </>
        ) : null}

        {step === 2 ? (
          <div className="overflow-hidden rounded-2xl ring-1 ring-glitch-border">
            <div className="relative aspect-[2/1] bg-glitch-surface">
              <Image
                src={coverPreview || "/topics/tech.webp"}
                alt=""
                fill
                className="object-cover"
                unoptimized={Boolean(coverPreview)}
              />
              <div className="absolute inset-0 bg-gradient-to-t from-glitch-bg to-transparent" />
            </div>
            <div className="space-y-3 p-5">
              <h2 className="font-display text-xl font-semibold text-glitch-text">{name || "Untitled"}</h2>
              <p className="text-sm text-glitch-muted">@{effectiveSlug}</p>
              <p className="text-sm text-glitch-text/90">
                {description || "A new GLITCH community (preview)."}
              </p>
              <div className="flex flex-wrap gap-2">
                <StatusBadge tone="accent">{visibility}</StatusBadge>
                <StatusBadge>{joinPolicy.replaceAll("_", " ")}</StatusBadge>
              </div>
              <div className="rounded-lg bg-glitch-bg/60 p-3 text-xs text-glitch-muted ring-1 ring-glitch-border">
                <p className="mb-1 font-medium text-glitch-text">
                  {live ? "Community Service defaults" : "Preview defaults (not created in DB)"}
                </p>
                <ul className="list-disc space-y-1 pl-4">
                  <li>@everyone role</li>
                  <li>Owner membership (you)</li>
                  <li>Default category</li>
                  <li>#general and #announcements</li>
                </ul>
              </div>
              <OwnedCommunityQuotaHint />
            </div>
          </div>
        ) : null}
      </div>

      {error ? (
        <div className="mt-4 flex flex-wrap items-center gap-3 text-sm text-red-300" role="alert">
          <span>{error}</span>
          {quotaHit ? (
            <Link href="/app/membership/personal" className="font-medium text-glitch-accent underline">
              {t("quota.upgrade")}
            </Link>
          ) : null}
        </div>
      ) : null}

      <div className="mt-8 flex justify-between gap-3">
        <Button
          type="button"
          variant="ghost"
          disabled={step === 0}
          onClick={() => setStep((s) => Math.max(0, s - 1))}
        >
          Back
        </Button>
        {step < STEPS.length - 1 ? (
          <Button
            type="button"
            className="gap-1.5 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90"
            disabled={busy}
            onClick={() => void next()}
          >
            {busy ? "Checking…" : "Continue"}
            <ArrowRight className="size-4" aria-hidden />
          </Button>
        ) : (
          <Button
            type="button"
            className="bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90"
            disabled={busy || (live && !accessToken)}
            onClick={() => void submit()}
          >
            {busy ? "Creating…" : "Create community"}
          </Button>
        )}
      </div>

      <p className="mt-6 text-center text-xs text-glitch-muted">
        Prefer browsing?{" "}
        <Link
          href="/app/discover/communities"
          className={cn(buttonVariants({ variant: "link" }), "h-auto p-0 text-glitch-accent")}
        >
          Return to Discover
        </Link>
      </p>
    </div>
  );
}

function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: React.ReactNode;
}) {
  return (
    <label className="block space-y-1.5">
      <span className="text-sm font-medium text-glitch-text">{label}</span>
      {hint ? <span className="block text-[11px] text-glitch-muted">{hint}</span> : null}
      {children}
    </label>
  );
}

function Choice({
  selected,
  title,
  help,
  onClick,
}: {
  selected: boolean;
  title: string;
  help: string;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        "rounded-xl px-3 py-3 text-left ring-1 transition",
        selected
          ? "bg-glitch-accent/10 ring-glitch-accent/50"
          : "bg-glitch-surface/40 ring-glitch-border hover:ring-glitch-border/80",
      )}
    >
      <p className="text-sm font-medium text-glitch-text">{title}</p>
      <p className="mt-1 text-xs text-glitch-muted">{help}</p>
    </button>
  );
}
