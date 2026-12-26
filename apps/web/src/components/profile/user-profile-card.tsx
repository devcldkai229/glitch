"use client";

import Link from "next/link";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Check, Copy, Lock } from "lucide-react";

import { CommunityIcon, UserAvatar } from "@/components/common/user-avatar";
import { DecoratedAvatar, Nameplate, ProfileDecor } from "@/components/cosmetics/decorations";
import { ProfileSocialActions } from "@/components/social/profile-social-actions";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { usePresence } from "@/hooks/use-presence";
import { useFormat, useT } from "@/i18n/provider";
import type { ProfileCardResponse } from "@/app/api/profile/[handle]/route";
import { bffFetch } from "@/lib/bff/client";
import { cn } from "@/lib/utils";

export function useProfileCard(handle: string | null) {
  return useQuery({
    queryKey: ["profile-card", handle],
    queryFn: () => bffFetch<ProfileCardResponse>(`/api/profile/${encodeURIComponent(handle ?? "")}`),
    enabled: Boolean(handle),
    staleTime: 60_000,
    retry: false,
  });
}

function bannerHue(seed: string): number {
  let h = 0;
  for (let i = 0; i < seed.length; i++) h = (h * 31 + seed.charCodeAt(i)) >>> 0;
  return h % 360;
}

/**
 * Someone's profile: identity on the left (banner, avatar with presence, name,
 * actions, dates), what you share on the right (about, mutual communities).
 * Only real data: Identity's public fields and Community's membership answers.
 */
export function UserProfileCard({
  handle,
  contextCommunityId,
  onNavigate,
}: {
  handle: string;
  contextCommunityId?: string;
  /** Called before the card navigates away (opening a DM): the dialog closes. */
  onNavigate?: () => void;
}) {
  const t = useT();
  const fmt = useFormat();
  const q = useProfileCard(handle);
  const presence = usePresence(q.data ? [q.data.id] : []);
  const [tab, setTab] = useState<"about" | "mutual">("about");
  const [copied, setCopied] = useState(false);

  if (q.isLoading) {
    return <div className="grid min-h-80 place-items-center text-sm text-glitch-muted">{t("profileCard.loading")}</div>;
  }
  if (q.isError || !q.data) {
    return (
      <div className="grid min-h-80 place-items-center px-6 text-center">
        <div>
          <p className="font-display text-lg font-semibold text-glitch-text">{t("profileCard.notFound")}</p>
          <p className="mt-1 text-sm text-glitch-muted">{t("profileCard.notFoundBody", { handle })}</p>
        </div>
      </div>
    );
  }

  const p = q.data;
  const online = presence[p.id];
  const hue = bannerHue(p.id);
  const here = contextCommunityId ? p.mutual.find((c) => c.id === contextCommunityId) : undefined;

  return (
    <ProfileDecor userId={p.id}>
    <div className="grid overflow-hidden md:grid-cols-[320px_minmax(0,1fr)]">
      <section className="bg-glitch-surface-2/60 pb-6">
        <div
          className="h-28"
          style={{ background: `linear-gradient(135deg, hsl(${hue} 55% 42%), hsl(${(hue + 50) % 360} 60% 28%))` }}
          aria-hidden
        />
        <div className="-mt-12 px-6">
          <DecoratedAvatar userId={p.id} size={80}>
            <UserAvatar
              name={p.displayName}
              dicebearSeed={p.avatarSeed}
              size="xl"
              status={online === undefined ? undefined : online ? "online" : "offline"}
              className="rounded-full ring-[6px] ring-glitch-surface-2"
            />
          </DecoratedAvatar>
          <Nameplate userId={p.id} className="-mx-2 mt-3 px-2 py-1">
            <h2 className="font-display text-2xl leading-tight font-semibold text-glitch-text">{p.displayName}</h2>
            <p className="font-mono text-sm text-glitch-muted">@{p.handle}</p>
          </Nameplate>
          {p.restricted ? (
            <p className="mt-2 inline-flex items-center gap-1.5 rounded-full bg-glitch-surface px-2.5 py-1 text-[12px] font-medium text-glitch-muted ring-1 ring-glitch-border">
              <Lock className="size-3.5" aria-hidden />
              {t("profileCard.privateBadge")}
            </p>
          ) : null}

          <div className="mt-4 flex items-start gap-2">
            <ProfileSocialActions userId={p.id} onNavigate={onNavigate} />
            <Button
              type="button"
              variant="outline"
              size="icon"
              aria-label={t("profileCard.copyHandle")}
              title={copied ? t("profileCard.copied") : t("profileCard.copyHandle")}
              onClick={() => {
                void navigator.clipboard?.writeText(`@${p.handle}`);
                setCopied(true);
                window.setTimeout(() => setCopied(false), 1500);
              }}
            >
              {copied ? <Check className="size-4" aria-hidden /> : <Copy className="size-4" aria-hidden />}
            </Button>
          </div>

          <dl className="mt-5 space-y-4 text-sm">
            <div>
              <dt className="text-[12px] font-semibold text-glitch-muted">{t("profileCard.memberSince")}</dt>
              <dd className="mt-0.5 text-glitch-text">{fmt.date(p.memberSince)}</dd>
            </div>
            {here?.joinedAt ? (
              <div>
                <dt className="text-[12px] font-semibold text-glitch-muted">{t("profileCard.joinedHere")}</dt>
                <dd className="mt-0.5 text-glitch-text">{fmt.date(here.joinedAt)}</dd>
              </div>
            ) : null}
          </dl>
        </div>
      </section>

      {p.restricted ? (
        <section className="grid min-h-80 place-items-center p-8 text-center">
          <div className="max-w-xs">
            <div className="mx-auto grid size-16 place-items-center rounded-full bg-glitch-surface-2 text-glitch-muted ring-1 ring-glitch-border">
              <Lock className="size-7" aria-hidden />
            </div>
            <p className="mt-4 font-display text-lg font-semibold text-glitch-text">{t("profileCard.privateTitle")}</p>
            <p className="mt-1.5 text-sm text-glitch-muted">{t("profileCard.privateBody", { name: p.displayName })}</p>
          </div>
        </section>
      ) : (
      <section className="flex min-h-80 flex-col p-6">
        <div role="tablist" className="flex gap-6 border-b border-glitch-border/70">
          {(
            [
              ["about", t("profileCard.about")],
              ["mutual", t("profileCard.mutual", { n: p.mutual.length })],
            ] as const
          ).map(([key, label]) => (
            <button
              key={key}
              type="button"
              role="tab"
              aria-selected={tab === key}
              onClick={() => setTab(key)}
              className={cn(
                "-mb-px border-b-2 pb-2.5 text-sm font-semibold outline-none focus-visible:text-glitch-text",
                tab === key ? "border-glitch-accent text-glitch-text" : "border-transparent text-glitch-muted hover:text-glitch-text",
              )}
            >
              {label}
            </button>
          ))}
        </div>

        {tab === "about" ? (
          p.bio ? (
            <p className="mt-5 text-[15px] leading-relaxed whitespace-pre-line text-glitch-text/90">{p.bio}</p>
          ) : (
            <div className="grid flex-1 place-items-center text-center">
              <p className="max-w-xs text-sm text-glitch-muted">{t("profileCard.noBio", { name: p.displayName })}</p>
            </div>
          )
        ) : p.mutual.length === 0 ? (
          <div className="grid flex-1 place-items-center text-center">
            <p className="max-w-xs text-sm text-glitch-muted">{t("profileCard.mutualNone")}</p>
          </div>
        ) : (
          <ul className="mt-4 space-y-1">
            {p.mutual.map((c) => (
              <li key={c.id}>
                <Link
                  href={`/app/communities/${encodeURIComponent(c.slug)}/workspace`}
                  className="flex items-center gap-3 rounded-lg px-2 py-2 hover:bg-glitch-surface-2 focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
                >
                  <CommunityIcon name={c.name} size="sm" />
                  <span className="min-w-0 flex-1 truncate text-sm font-medium text-glitch-text">{c.name}</span>
                  {c.joinedAt ? (
                    <span className="shrink-0 text-[11px] text-glitch-muted">{fmt.date(c.joinedAt)}</span>
                  ) : null}
                </Link>
              </li>
            ))}
          </ul>
        )}
      </section>
      )}
    </div>
    </ProfileDecor>
  );
}

/** The card in a dialog (from a name/avatar anywhere in the app). */
export function UserProfileDialog({
  handle,
  open,
  onOpenChange,
  contextCommunityId,
}: {
  handle: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  contextCommunityId?: string;
}) {
  const t = useT();
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[calc(100%-2rem)] gap-0 overflow-hidden p-0 sm:max-w-3xl">
        <DialogTitle className="sr-only">{t("profileCard.title", { handle })}</DialogTitle>
        {open ? <UserProfileCard handle={handle} contextCommunityId={contextCommunityId} onNavigate={() => onOpenChange(false)} /> : null}
      </DialogContent>
    </Dialog>
  );
}
