"use client";

import Image from "next/image";
import Link from "next/link";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";

import { CommunityPreviewProvider } from "@/components/community/community-preview-provider";
import { StatusBadge } from "@/components/community/status-badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { inviteByCode } from "@/data/community/fixtures";
import { newIdempotencyKey } from "@/hooks/use-community-access-token";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { IdentityApiError } from "@/lib/api/errors";
import { getCommunityClient } from "@/lib/community/community-client";
import { attemptInviteRedeem } from "@/lib/community/membership";
import { cn } from "@/lib/utils";
import { useCommunityPreviewStore } from "@/stores/community-preview-store";

export function InviteView({ code }: { code: string }) {
  return (
    <CommunityPreviewProvider>
      <InviteViewInner code={code} />
    </CommunityPreviewProvider>
  );
}

function InviteViewInner({ code }: { code: string }) {
  const { live, accessToken } = useLiveCommunityGate();
  if (live) {
    return <LiveInviteView code={code} accessToken={accessToken} />;
  }
  return <FixtureInviteView code={code} />;
}

function LiveInviteView({
  code,
  accessToken,
}: {
  code: string;
  accessToken: string | undefined;
}) {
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
        Loading invite…
      </main>
    );
  }

  if (previewQ.isError || !previewQ.data) {
    return (
      <main className="flex min-h-svh flex-col items-center justify-center bg-glitch-bg px-4 text-center text-glitch-text">
        <h1 className="font-display text-2xl font-semibold">Invite not found</h1>
        <p className="mt-2 max-w-sm text-sm text-glitch-muted">
          {previewQ.error instanceof Error
            ? previewQ.error.message
            : "This invite code is invalid or expired."}
        </p>
        <Link
          href="/app/discover/communities"
          className={cn(buttonVariants({ variant: "link" }), "mt-4 text-glitch-accent")}
        >
          Browse Discover
        </Link>
      </main>
    );
  }

  const preview = previewQ.data;
  const workspaceHref = `/app/communities/${preview.slug}/workspace`;

  async function onRedeem() {
    if (!accessToken) {
      setMessage("Sign in to redeem this invite.");
      return;
    }
    setBusy(true);
    setMessage(null);
    try {
      const out = await getCommunityClient().redeemInvite(
        accessToken,
        code,
        newIdempotencyKey(),
      );
      setRedeemed(true);
      setMessage(
        out.status === "PENDING"
          ? "Invite accepted — join pending approval."
          : "Invite redeemed. You can open the community.",
      );
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setMessage(e?.message ?? "Redeem failed.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="min-h-svh bg-glitch-bg text-glitch-text">
      <div className="relative h-64 w-full bg-glitch-surface sm:h-80">
        <div className="absolute inset-0 bg-gradient-to-t from-glitch-bg via-glitch-bg/60 to-transparent" />
      </div>
      <div className="mx-auto max-w-lg px-4 pb-16 -mt-16">
        <div className="rounded-2xl bg-glitch-surface/90 p-6 shadow-xl ring-1 ring-glitch-border backdrop-blur">
          <div className="mb-3 flex flex-wrap gap-2">
            <StatusBadge tone="ok">VALID</StatusBadge>
            {preview.require_approval ? (
              <StatusBadge tone="warn">Requires approval</StatusBadge>
            ) : null}
            <StatusBadge>{preview.visibility}</StatusBadge>
          </div>
          <h1 className="font-display text-2xl font-semibold">{preview.name}</h1>
          <p className="mt-3 text-xs text-glitch-muted">
            {preview.member_count.toLocaleString()} members · @{preview.slug}
          </p>
          <dl className="mt-4 grid grid-cols-2 gap-2 text-xs text-glitch-muted">
            <div>
              <dt className="text-glitch-text/80">Expires</dt>
              <dd>
                {preview.expires_at
                  ? new Date(preview.expires_at).toLocaleDateString()
                  : "—"}
              </dd>
            </div>
            <div>
              <dt className="text-glitch-text/80">Join policy</dt>
              <dd>{preview.join_policy}</dd>
            </div>
          </dl>

          <div className="mt-6 flex flex-col gap-2 sm:flex-row">
            {redeemed ? (
              <Link
                href={workspaceHref}
                className={cn(
                  buttonVariants(),
                  "bg-glitch-accent text-center text-glitch-bg hover:bg-glitch-accent/90",
                )}
              >
                Open community
              </Link>
            ) : (
              <Button
                type="button"
                disabled={busy || !accessToken}
                className="bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90 disabled:opacity-50"
                onClick={() => void onRedeem()}
              >
                {!accessToken
                  ? "Sign in to redeem"
                  : preview.require_approval
                    ? "Accept & request"
                    : "Accept invite"}
              </Button>
            )}
            <Link
              href={`/app/communities/${preview.slug}`}
              className={cn(
                buttonVariants({ variant: "outline" }),
                "border-glitch-border text-center",
              )}
            >
              View community
            </Link>
          </div>

          {message ? (
            <p className="mt-4 text-sm text-glitch-muted" role="status">
              {message}
            </p>
          ) : null}
          <p className="mt-4 text-[11px] text-glitch-muted">
            Live redeem via Community #51 (Idempotency-Key).
          </p>
        </div>
      </div>
    </main>
  );
}

function FixtureInviteView({ code }: { code: string }) {
  const redeemInvite = useCommunityPreviewStore((s) => s.redeemInvite);
  const getById = useCommunityPreviewStore((s) => s.getById);
  const membershipOf = useCommunityPreviewStore((s) => s.membershipOf);
  const [message, setMessage] = useState<string | null>(null);

  const invite = inviteByCode(code);
  const community = invite ? getById(invite.communityId) : undefined;
  const membership = community ? membershipOf(community.id) : "NONE";

  const statusTone = !invite
    ? ("danger" as const)
    : invite.status === "VALID"
      ? ("ok" as const)
      : invite.status === "EXPIRED" || invite.status === "EXHAUSTED"
        ? ("warn" as const)
        : ("danger" as const);

  function onRedeem() {
    if (!invite || !community) return;
    const preview = attemptInviteRedeem(invite, community, membership);
    if (!preview.ok) {
      setMessage(preview.reason);
      return;
    }
    const result = redeemInvite(code);
    setMessage(result.message);
  }

  if (!invite || !community) {
    return (
      <main className="flex min-h-svh flex-col items-center justify-center bg-glitch-bg px-4 text-center text-glitch-text">
        <h1 className="font-display text-2xl font-semibold">Invite not found</h1>
        <p className="mt-2 max-w-sm text-sm text-glitch-muted">
          This preview code is unknown. Try{" "}
          <code className="text-glitch-accent">demo-open</code>.
        </p>
        <Link
          href="/app/discover/communities"
          className={cn(buttonVariants({ variant: "link" }), "mt-4 text-glitch-accent")}
        >
          Browse Discover
        </Link>
      </main>
    );
  }

  const canRedeem =
    invite.status === "VALID" &&
    membership !== "ACTIVE" &&
    membership !== "BANNED";

  return (
    <main className="min-h-svh bg-glitch-bg text-glitch-text">
      <div className="relative h-64 w-full sm:h-80">
        <Image
          src={community.coverImage}
          alt=""
          fill
          priority
          className="object-cover"
          sizes="100vw"
        />
        <div className="absolute inset-0 bg-gradient-to-t from-glitch-bg via-glitch-bg/60 to-transparent" />
      </div>
      <div className="mx-auto max-w-lg px-4 pb-16 -mt-16">
        <div className="rounded-2xl bg-glitch-surface/90 p-6 shadow-xl ring-1 ring-glitch-border backdrop-blur">
          <div className="mb-3 flex flex-wrap gap-2">
            <StatusBadge tone={statusTone}>{invite.status}</StatusBadge>
            {invite.requireApproval ? (
              <StatusBadge tone="warn">Requires approval</StatusBadge>
            ) : null}
            <StatusBadge>{community.visibility}</StatusBadge>
          </div>
          <h1 className="font-display text-2xl font-semibold">{community.name}</h1>
          <p className="mt-2 text-sm text-glitch-muted">{community.description}</p>
          <p className="mt-3 text-xs text-glitch-muted">
            {community.memberCount.toLocaleString()} members · code{" "}
            <code className="text-glitch-accent">{invite.code}</code> (fictitious)
          </p>
          <dl className="mt-4 grid grid-cols-2 gap-2 text-xs text-glitch-muted">
            <div>
              <dt className="text-glitch-text/80">Expires</dt>
              <dd>
                {invite.expiresAt
                  ? new Date(invite.expiresAt).toLocaleDateString()
                  : "—"}
              </dd>
            </div>
            <div>
              <dt className="text-glitch-text/80">Uses left</dt>
              <dd>
                {invite.usesRemaining == null
                  ? "—"
                  : `${invite.usesRemaining}${invite.maxUses != null ? ` / ${invite.maxUses}` : ""}`}
              </dd>
            </div>
          </dl>

          <div className="mt-6 flex flex-col gap-2 sm:flex-row">
            {membership === "ACTIVE" ? (
              <Link
                href={`/app/communities/${community.slug}/workspace`}
                className={cn(
                  buttonVariants(),
                  "bg-glitch-accent text-center text-glitch-bg hover:bg-glitch-accent/90",
                )}
              >
                Open community
              </Link>
            ) : (
              <Button
                type="button"
                disabled={!canRedeem}
                className="bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90 disabled:opacity-50"
                onClick={onRedeem}
              >
                {invite.requireApproval ? "Accept & request" : "Accept invite"}
              </Button>
            )}
            <Link
              href={`/app/communities/${community.slug}`}
              className={cn(
                buttonVariants({ variant: "outline" }),
                "border-glitch-border text-center",
              )}
            >
              View preview
            </Link>
          </div>

          {message ? (
            <p className="mt-4 text-sm text-glitch-muted" role="status">
              {message}
            </p>
          ) : null}
          <p className="mt-4 text-[11px] text-glitch-muted">
            Local preview only — does not create a real session or redeem against
            Community Service.
          </p>
        </div>
      </div>
    </main>
  );
}
