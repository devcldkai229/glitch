"use client";

import Link from "next/link";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Check, Copy, MessageCircle } from "lucide-react";

import { CommunityIcon, UserAvatar } from "@/components/common/user-avatar";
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
export function UserProfileCard({ handle, contextCommunityId }: { handle: string; contextCommunityId?: string }) {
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
    <div className="grid overflow-hidden md:grid-cols-[320px_minmax(0,1fr)]">
      <section className="bg-glitch-surface-2/60 pb-6">
        <div
          className="h-28"
          style={{ background: `linear-gradient(135deg, hsl(${hue} 55% 42%), hsl(${(hue + 50) % 360} 60% 28%))` }}
          aria-hidden
        />
        <div className="-mt-12 px-6">
          <UserAvatar
            name={p.displayName}
            dicebearSeed={p.avatarSeed}
            size="xl"
            status={online === undefined ? undefined : online ? "online" : "offline"}
            className="rounded-full ring-[6px] ring-glitch-surface-2"
          />
          <h2 className="mt-3 font-display text-2xl leading-tight font-semibold text-glitch-text">{p.displayName}</h2>
          <p className="font-mono text-sm text-glitch-muted">@{p.handle}</p>

          <div className="mt-4 flex gap-2">
            <Button
              type="button"
              disabled
              title={t("profileCard.messageSoon")}
              className="flex-1 gap-1.5 bg-glitch-accent text-glitch-bg"
            >
              <MessageCircle className="size-4" aria-hidden />
              {t("profileCard.message")}
            </Button>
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
          <p className="mt-1.5 text-[11px] text-glitch-muted">{t("profileCard.messageSoon")}</p>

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
    </div>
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
        {open ? <UserProfileCard handle={handle} contextCommunityId={contextCommunityId} /> : null}
      </DialogContent>
    </Dialog>
  );
}
