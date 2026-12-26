"use client";

import { TopicPicker } from "@/components/community/topic-picker";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, ArrowRight, Check } from "lucide-react";

import { StatusBadge } from "@/components/community/status-badge";
import { OwnedCommunityQuotaHint } from "@/components/subscription/entitlement-hint";
import { Button, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { CommunityVisibility, CreateCommunityDraft, JoinPolicy } from "@/data/community/types";
import { newIdempotencyKey, useCommunityAccessToken } from "@/hooks/use-community-access-token";
import { useT } from "@/i18n/provider";
import { IdentityApiError } from "@/lib/api/errors";
import { bffKeys } from "@/lib/bff/query-keys";
import { getCommunityClient } from "@/lib/community/community-client";
import { createCommunityBodyFromDraft } from "@/lib/community/mappers";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { isValidCommunitySlug, normalizeCommunitySlug, slugFromName } from "@/lib/community/slug";
import { quotaMessage } from "@/lib/messaging/quota";
import { cn } from "@/lib/utils";

const STEPS = ["identity", "access", "review"] as const;

export function CreateWizard() {
  const router = useRouter();
  const { accessToken, status: authStatus } = useCommunityAccessToken();
  const queryClient = useQueryClient();
  const t = useT();
  const [step, setStep] = useState(0);
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [slugTouched, setSlugTouched] = useState(false);
  const [description, setDescription] = useState("");
  const [visibility, setVisibility] = useState<CommunityVisibility>("PUBLIC");
  const [joinPolicy, setJoinPolicy] = useState<JoinPolicy>("OPEN");
  const [topicKeys, setTopicKeys] = useState<string[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [quotaHit, setQuotaHit] = useState(false);
  const [busy, setBusy] = useState(false);
  const [slugHint, setSlugHint] = useState<string | null>(null);

  const effectiveSlug = slugTouched ? normalizeCommunitySlug(slug) : slugFromName(name);

  const draft: CreateCommunityDraft = useMemo(
    () => ({ name, slug: effectiveSlug, description, visibility, joinPolicy, topicKeys, coverPreview: null, iconPreview: null }),
    [name, effectiveSlug, description, visibility, joinPolicy, topicKeys],
  );

  function onNameChange(value: string) {
    setName(value);
    if (!slugTouched) setSlug(slugFromName(value));
  }

  async function next() {
    setError(null);
    setSlugHint(null);
    if (step === 0) {
      if (!name.trim()) {
        setError(t("createCommunity.nameRequired"));
        return;
      }
      if (!isValidCommunitySlug(effectiveSlug)) {
        setError(t("createCommunity.slugInvalid"));
        return;
      }
      if (!accessToken) {
        setError(t("createCommunity.signInHint"));
        return;
      }
      setBusy(true);
      try {
        const avail = await getCommunityClient().checkSlug(accessToken, effectiveSlug);
        if (!avail.available) {
          setError(t("createCommunity.slugTaken", { slug: avail.normalized }));
          return;
        }
        setSlugHint(t("createCommunity.slugFree", { slug: avail.normalized }));
      } catch {
        setError(t("createCommunity.slugCheckFailed"));
        return;
      } finally {
        setBusy(false);
      }
    }
    setStep((s) => Math.min(s + 1, STEPS.length - 1));
  }

  async function submit() {
    setError(null);
    if (!accessToken) {
      setError(t("createCommunity.signInHint"));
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
      void queryClient.invalidateQueries({ queryKey: bffKeys.shell });
      router.push(`/app/communities/${created.slug}/workspace`);
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      if (e?.code === "QUOTA_EXCEEDED") {
        setQuotaHit(true);
        setError(quotaMessage(t, e));
      } else {
        setError(e?.status === 503 ? t("quota.unavailable") : t("common.somethingWrong"));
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
        {t("createCommunity.back")}
      </Link>

      <h1 className="font-display text-2xl font-semibold text-glitch-text sm:text-3xl">{t("createCommunity.title")}</h1>
      <p className="mt-2 text-sm text-glitch-muted">{t("createCommunity.subtitle")}</p>
      {authStatus === "unauthenticated" ? (
        <p className="mt-2 text-sm text-amber-700 dark:text-amber-200/90" role="status">
          {t("createCommunity.signInHint")}
        </p>
      ) : null}

      <ol className="mt-8 flex gap-2">
        {STEPS.map((key, i) => (
          <li
            key={key}
            aria-current={i === step ? "step" : undefined}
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
            {t(`createCommunity.steps.${key}`)}
          </li>
        ))}
      </ol>

      <div className="mt-8 space-y-5">
        {step === 0 ? (
          <>
            <Field label={t("createCommunity.name")}>
              <Input
                value={name}
                onChange={(e) => onNameChange(e.target.value)}
                placeholder={t("createCommunity.namePlaceholder")}
                className="border-glitch-border bg-glitch-surface/60"
              />
            </Field>
            <Field label={t("createCommunity.slug")} hint={t("createCommunity.slugHint")}>
              <Input
                value={slugTouched ? slug : effectiveSlug}
                onChange={(e) => {
                  setSlugTouched(true);
                  setSlug(e.target.value);
                  setSlugHint(null);
                }}
                placeholder={t("createCommunity.slugPlaceholder")}
                className="border-glitch-border bg-glitch-surface/60"
              />
            </Field>
            {slugHint ? (
              <p className="text-xs text-emerald-700 dark:text-emerald-300/90" role="status">
                {slugHint}
              </p>
            ) : null}
            <Field label={t("createCommunity.description")}>
              <textarea
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                rows={3}
                className="w-full rounded-lg border border-glitch-border bg-glitch-surface/60 px-3 py-2 text-sm text-glitch-text outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
                placeholder={t("createCommunity.descriptionPlaceholder")}
              />
            </Field>
          </>
        ) : null}

        {step === 1 ? (
          <>
            <Field label={t("createCommunity.visibility")}>
              <div className="grid gap-2 sm:grid-cols-2">
                {(
                  [
                    ["PUBLIC", t("createCommunity.publicHelp")],
                    ["PRIVATE", t("createCommunity.privateHelp")],
                  ] as const
                ).map(([value, help]) => (
                  <Choice
                    key={value}
                    selected={visibility === value}
                    title={t(`communityPage.visibility.${value}`)}
                    help={help}
                    onClick={() => setVisibility(value)}
                  />
                ))}
              </div>
            </Field>
            <Field label={t("createCommunity.joinPolicy")}>
              <div className="grid gap-2">
                {(
                  [
                    ["OPEN", t("createCommunity.openHelp")],
                    ["APPROVAL", t("createCommunity.approvalHelp")],
                    ["INVITE_ONLY", t("createCommunity.inviteHelp")],
                  ] as const
                ).map(([value, help]) => (
                  <Choice
                    key={value}
                    selected={joinPolicy === value}
                    title={t(`communityPage.policy.${value}`)}
                    help={help}
                    onClick={() => setJoinPolicy(value)}
                  />
                ))}
              </div>
            </Field>
            <Field label={t("topicPicker.label")}>
              <TopicPicker value={topicKeys} onChange={setTopicKeys} />
            </Field>
            <p className="text-xs text-glitch-muted">{t("createCommunity.separateNote")}</p>
          </>
        ) : null}

        {step === 2 ? (
          <div className="overflow-hidden rounded-2xl ring-1 ring-glitch-border">
            <div className="space-y-3 p-5">
              <h2 className="font-display text-xl font-semibold text-glitch-text">
                {name || t("createCommunity.untitled")}
              </h2>
              <p className="text-sm text-glitch-muted">@{effectiveSlug}</p>
              <p className="text-sm text-glitch-text/90">{description || t("createCommunity.defaultDescription")}</p>
              <div className="flex flex-wrap gap-2">
                <StatusBadge tone="accent">{t(`communityPage.visibility.${visibility}`)}</StatusBadge>
                <StatusBadge>{t(`communityPage.policy.${joinPolicy}`)}</StatusBadge>
              </div>
              <div className="rounded-lg bg-glitch-bg/60 p-3 text-xs text-glitch-muted ring-1 ring-glitch-border">
                <p className="mb-1 font-medium text-glitch-text">{t("createCommunity.reviewDefaults")}</p>
                <ul className="list-disc space-y-1 pl-4">
                  <li>{t("createCommunity.d1")}</li>
                  <li>{t("createCommunity.d2")}</li>
                  <li>{t("createCommunity.d3")}</li>
                  <li>{t("createCommunity.d4")}</li>
                </ul>
              </div>
              <OwnedCommunityQuotaHint />
            </div>
          </div>
        ) : null}
      </div>

      {error ? (
        <div className="mt-4 flex flex-wrap items-center gap-3 text-sm text-red-700 dark:text-red-300" role="alert">
          <span>{error}</span>
          {quotaHit ? (
            <Link href="/app/membership/personal" className="font-medium text-glitch-accent underline">
              {t("quota.upgrade")}
            </Link>
          ) : null}
        </div>
      ) : null}

      <div className="mt-8 flex justify-between gap-3">
        <Button type="button" variant="ghost" disabled={step === 0} onClick={() => setStep((s) => Math.max(0, s - 1))}>
          {t("createCommunity.back2")}
        </Button>
        {step < STEPS.length - 1 ? (
          <Button
            type="button"
            className="gap-1.5 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90"
            disabled={busy}
            onClick={() => void next()}
          >
            {busy ? t("createCommunity.checking") : t("createCommunity.continue")}
            <ArrowRight className="size-4" aria-hidden />
          </Button>
        ) : (
          <Button
            type="button"
            className="bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90"
            disabled={busy || !accessToken}
            onClick={() => void submit()}
          >
            {busy ? t("createCommunity.creating") : t("createCommunity.create")}
          </Button>
        )}
      </div>

      <p className="mt-6 text-center text-xs text-glitch-muted">
        {t("createCommunity.browse")}{" "}
        <Link
          href="/app/discover/communities"
          className={cn(buttonVariants({ variant: "link" }), "h-auto p-0 text-glitch-accent")}
        >
          {t("createCommunity.return")}
        </Link>
      </p>
    </div>
  );
}

function Field({ label, hint, children }: { label: string; hint?: string; children: React.ReactNode }) {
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
      aria-pressed={selected}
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
