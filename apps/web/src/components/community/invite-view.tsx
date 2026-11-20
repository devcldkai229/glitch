"use client";

import Link from "next/link";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";

import { StatusBadge } from "@/components/community/status-badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { newIdempotencyKey } from "@/hooks/use-community-access-token";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { useFormat, useT } from "@/i18n/provider";
import { IdentityApiError } from "@/lib/api/errors";
import { getCommunityClient } from "@/lib/community/community-client";
import { cn } from "@/lib/utils";

/** Invite landing page: public preview (#50) and redeem (#51) with the session token. */
export function InviteView({ code }: { code: string }) {
  const { accessToken } = useLiveCommunityGate();
  const t = useT();
  const fmt = useFormat();
  const [message, setMessage] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [redeemed, setRedeemed] = useState(false);

  const previewQ = useQuery({
    queryKey: ["community", "invite-preview", code],
    queryFn: () => getCommunityClient().previewInvite(code),
    retry: false,
  });

  if (previewQ.isLoading) {
    return (
      <main className="flex min-h-svh items-center justify-center bg-glitch-bg text-sm text-glitch-muted">
        {t("invite.loading")}
      </main>
    );
  }

  if (previewQ.isError || !previewQ.data) {
    return (
      <main className="flex min-h-svh flex-col items-center justify-center bg-glitch-bg px-4 text-center text-glitch-text">
        <h1 className="font-display text-2xl font-semibold">{t("invite.notFound")}</h1>
        <p className="mt-2 max-w-sm text-sm text-glitch-muted">{t("invite.notFoundBody")}</p>
        <Link
          href="/app/discover/communities"
          className={cn(buttonVariants({ variant: "link" }), "mt-4 text-glitch-accent")}
        >
          {t("invite.browse")}
        </Link>
      </main>
    );
  }

  const preview = previewQ.data;
  const workspaceHref = `/app/communities/${preview.slug}/workspace`;

  async function onRedeem() {
    if (!accessToken) {
      setMessage(t("invite.signIn"));
      return;
    }
    setBusy(true);
    setMessage(null);
    try {
      const out = await getCommunityClient().redeemInvite(accessToken, code, newIdempotencyKey());
      setRedeemed(true);
      setMessage(out.status === "PENDING" ? t("invite.pending") : t("invite.done"));
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setMessage(e && e.status < 500 && e.message ? e.message : t("invite.failed"));
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="min-h-svh bg-glitch-bg text-glitch-text">
      <div className="relative h-48 w-full bg-glitch-surface sm:h-64">
        <div className="absolute inset-0 bg-linear-to-t from-glitch-bg via-glitch-bg/60 to-transparent" />
      </div>
      <div className="mx-auto -mt-16 max-w-lg px-4 pb-16">
        <div className="rounded-2xl bg-glitch-surface/90 p-6 shadow-xl ring-1 ring-glitch-border backdrop-blur">
          <div className="mb-3 flex flex-wrap gap-2">
            <StatusBadge tone="ok">{t("invite.valid")}</StatusBadge>
            {preview.require_approval ? <StatusBadge tone="warn">{t("invite.needsApproval")}</StatusBadge> : null}
            <StatusBadge>{t(`communityPage.visibility.${preview.visibility}`)}</StatusBadge>
          </div>
          <h1 className="font-display text-2xl font-semibold">{preview.name}</h1>
          <p className="mt-3 text-xs text-glitch-muted">
            {t("communityPage.handle", {
              slug: preview.slug,
              members: t("members.summary", { count: preview.member_count }),
            })}
          </p>
          <dl className="mt-4 grid grid-cols-2 gap-2 text-xs text-glitch-muted">
            <div>
              <dt className="text-glitch-text/80">{t("invite.expires")}</dt>
              <dd>{preview.expires_at ? fmt.date(preview.expires_at) : t("invite.never")}</dd>
            </div>
            <div>
              <dt className="text-glitch-text/80">{t("invite.policy")}</dt>
              <dd>{t(`communityPage.policy.${preview.join_policy}`)}</dd>
            </div>
          </dl>

          <div className="mt-6 flex flex-col gap-2 sm:flex-row">
            {redeemed ? (
              <Link
                href={workspaceHref}
                className={cn(buttonVariants(), "bg-glitch-accent text-center text-glitch-bg hover:bg-glitch-accent/90")}
              >
                {t("invite.open")}
              </Link>
            ) : (
              <Button
                type="button"
                disabled={busy || !accessToken}
                className="bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90 disabled:opacity-50"
                onClick={() => void onRedeem()}
              >
                {!accessToken
                  ? t("invite.signInToRedeem")
                  : preview.require_approval
                    ? t("invite.acceptRequest")
                    : t("invite.accept")}
              </Button>
            )}
            <Link
              href={`/app/communities/${preview.slug}`}
              className={cn(buttonVariants({ variant: "outline" }), "border-glitch-border text-center")}
            >
              {t("invite.view")}
            </Link>
          </div>

          {message ? (
            <p className="mt-4 text-sm text-glitch-muted" role="status">
              {message}
            </p>
          ) : null}
        </div>
      </div>
    </main>
  );
}
