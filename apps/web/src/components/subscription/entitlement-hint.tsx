"use client";

import Link from "next/link";

import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";
import {
  entitlementFor,
  isExhausted,
  usageFor,
} from "@/lib/subscription/selectors";
import { DEMO_USER_ID } from "@/data/subscription/types";
import { formatStorageMb } from "@/lib/subscription/format";

/** Presentational only — does not authorize or call Subscription APIs. */
export function OwnedCommunityQuotaHint() {
  const state = useSubscriptionPreviewStore();
  const ent = entitlementFor(
    state,
    "USER",
    DEMO_USER_ID,
    "community.owned_max",
  );
  const usage = usageFor(state, "USER", DEMO_USER_ID, "community.owned_max");
  const consumed = usage?.consumed ?? state.ownedCommunityCount;
  const limit = ent?.hardLimit ?? 5;
  const exhausted = isExhausted(consumed, 0, limit);

  return (
    <p className="text-xs text-glitch-muted">
      Owned communities (preview): {consumed} / {limit}.
      {exhausted ? (
        <>
          {" "}
          Limit reached —{" "}
          <Link
            href="/app/membership/personal"
            className="text-glitch-accent underline"
          >
            explore personal Plus
          </Link>
          . Community Pro does not raise this USER-scoped limit.
        </>
      ) : null}
    </p>
  );
}

export function CommunityChannelQuotaHint({
  communityId,
  communitySlug,
}: {
  communityId: string;
  communitySlug: string;
}) {
  const state = useSubscriptionPreviewStore();
  const ent = entitlementFor(
    state,
    "COMMUNITY",
    communityId,
    "community.channel_max",
  );
  const usage = usageFor(
    state,
    "COMMUNITY",
    communityId,
    "community.channel_max",
  );
  const consumed = usage?.consumed ?? 0;
  const limit = ent?.hardLimit ?? 100;
  const near = consumed / limit >= 0.85;

  if (!near) return null;

  return (
    <p className="text-xs text-amber-200/90">
      Channel capacity preview {consumed} / {limit}.{" "}
      <Link
        href={`/app/communities/${communitySlug}/settings/membership/plans`}
        className="underline"
      >
        Review community plan
      </Link>
    </p>
  );
}

export function AttachmentQuotaHint({ communityId }: { communityId: string }) {
  const state = useSubscriptionPreviewStore();
  const ent = entitlementFor(
    state,
    "COMMUNITY",
    communityId,
    "message.attachment_max_mb",
  );
  const mb = ent?.hardLimit ?? 10;

  return (
    <p className="text-[10px] text-glitch-muted">
      Max attachment size for this community (preview): {formatStorageMb(mb)}.
      Not a live Subscription API check.
    </p>
  );
}
