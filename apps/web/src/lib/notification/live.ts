/**
 * Live Notification Service view model (notification-api-plan #1–#10).
 * Pure: wire → view, human copy, day grouping. node --test covers it.
 */

import { INTL_TAG } from "../../i18n/config.ts";
import { currentLocale, currentTimeZone, tNow } from "../../i18n/now.ts";
import { isAssistantUser } from "../qa/assistant.ts";

export type NotificationWire = {
  id: string;
  type: "MENTION" | "REPLY" | "INVITE" | "SYSTEM" | "FRIEND_REQUEST" | "FRIEND_ACCEPTED" | "DIRECT_MESSAGE" | "LIVE_STARTED" | "PAYMENT" | "MEETING_NOTES";
  community_id: string | null;
  channel_id: string | null;
  actor_user_id: string | null;
  object_type: string | null;
  object_id: string | null;
  object_seq: number | null;
  thread_id: string | null;
  title: string | null;
  body_preview: string | null;
  read: boolean;
  read_at: string | null;
  created_at: string;
};

export type ProfileLite = { displayName: string; handle: string; avatarSeed?: string | null };

export type NotificationPageWire = {
  items: NotificationWire[];
  next_cursor: string | null;
  profiles: Record<string, ProfileLite>;
};

export type LiveNotification = {
  id: string;
  type: NotificationWire["type"];
  /** Short sentence: "Kai mentioned you in Dev". */
  headline: string;
  preview: string | null;
  actor: ProfileLite | null;
  /** The other user (friend events: requester or accepter). */
  actorId: string | null;
  communityId: string | null;
  communityName: string | null;
  channelId: string | null;
  /** The object the notification is about (a broadcast for LIVE_STARTED). */
  objectId: string | null;
  /** SYSTEM event code (e.g. "member.join_requested"); null for other types. */
  systemCode: string | null;
  /** PAYMENT: where the money was for (TOPUP, SUBSCRIPTION); opens its page. */
  paymentPurpose: string | null;
  /** SYSTEM catchup.digest_ready (AI-5): the local date of the daily digest it opens. */
  digestDate: string | null;
  read: boolean;
  createdAt: string;
};

const SYSTEM_COPY: Record<string, (community: string, who: string) => string> = {
  "member.join_requested": (c, who) => tNow("notif.joinRequest", { who, where: c }),
  "member.join_approved": (c) => tNow("notif.joinApproved", { where: c }),
  "member.join_rejected": (c) => tNow("notif.joinRejected", { where: c }),
  "member.kicked": (c) => tNow("notif.kicked", { where: c }),
  "member.banned": (c) => tNow("notif.banned", { where: c }),
  "community.ownership_transferred": (c) => tNow("notif.ownership", { where: c }),
};

const DAILY_DIGEST = "catchup.digest_ready";

/** The daily digest row's preview: {local_date, communities} written by Notification. */
export function dailyDigestPreview(raw: string | null): { date: string | null; communities: number } {
  try {
    const v = raw ? (JSON.parse(raw) as { local_date?: unknown; communities?: unknown }) : {};
    const date = typeof v.local_date === "string" && /^\d{4}-\d{2}-\d{2}$/.test(v.local_date) ? v.local_date : null;
    return { date, communities: typeof v.communities === "number" ? v.communities : 0 };
  } catch {
    return { date: null, communities: 0 };
  }
}

type PaymentPreview = { purpose?: string; amount_minor?: number; currency?: string; refund_reason?: string; failure_code?: string };

/** Parses a PAYMENT row's preview (a small JSON object written by Notification). */
export function paymentPreview(raw: string | null): PaymentPreview {
  if (!raw) return {};
  try {
    const v = JSON.parse(raw) as unknown;
    return v && typeof v === "object" ? (v as PaymentPreview) : {};
  } catch {
    return {};
  }
}

function money(p: PaymentPreview): string {
  const amount = p.amount_minor ?? 0;
  const currency = p.currency || "VND";
  try {
    return new Intl.NumberFormat(INTL_TAG[currentLocale()], { style: "currency", currency, maximumFractionDigits: 0 }).format(amount);
  } catch {
    return `${amount} ${currency}`;
  }
}

const REFUND_REASON: Record<string, string> = {
  SAGA_COMPENSATION: "notif.payment.reason.compensation",
  LATE_PAYMENT: "notif.payment.reason.late",
  DUPLICATE_PAYMENT: "notif.payment.reason.duplicate",
  OPERATOR: "notif.payment.reason.operator",
};

/** Headline and detail line of a PAYMENT row (title = the payment event). */
export function paymentCopy(event: string | null, raw: string | null): { headline: string; detail: string | null } {
  const p = paymentPreview(raw);
  const amount = money(p);
  const what = p.purpose === "TOPUP" ? "Topup" : p.purpose === "SUBSCRIPTION" ? "Subscription" : "";
  switch (event) {
    case "payment.succeeded":
      return { headline: tNow(`notif.payment.paid${what}`, { amount }), detail: null };
    case "payment.refunded": {
      const key = p.refund_reason ? REFUND_REASON[p.refund_reason] : undefined;
      return { headline: tNow("notif.payment.refunded", { amount }), detail: key ? tNow(key) : null };
    }
    case "payment.refund_failed":
      return { headline: tNow("notif.payment.refundDelayed", { amount }), detail: tNow("notif.payment.refundDelayedDetail") };
    case "payment.failed":
      return { headline: tNow("notif.payment.failed", { amount }), detail: tNow("notif.payment.failedDetail") };
  }
  return { headline: tNow("notif.accountUpdate"), detail: null };
}

export function toLive(
  w: NotificationWire,
  profiles: Record<string, ProfileLite>,
  communityNames: Record<string, string>,
): LiveNotification {
  const actor = w.actor_user_id ? (profiles[w.actor_user_id] ?? null) : null;
  const community = w.community_id ? (communityNames[w.community_id] ?? null) : null;
  // GLITCH Assistant (AI-3) has no Identity profile.
  const who = isAssistantUser(w.actor_user_id) ? tNow("qa.assistantName") : actor?.displayName || tNow("notif.someone");
  const v = { who, where: community ?? "" };
  let headline: string;
  switch (w.type) {
    case "MENTION":
      headline = tNow(community ? "notif.mentionedIn" : "notif.mentioned", v);
      break;
    case "REPLY":
      headline = tNow(community ? "notif.repliedIn" : "notif.replied", v);
      break;
    case "INVITE":
      headline = tNow(community ? "notif.invitedTo" : "notif.invited", v);
      break;
    case "FRIEND_REQUEST":
      headline = tNow("notif.friendRequest", v);
      break;
    case "FRIEND_ACCEPTED":
      headline = tNow("notif.friendAccepted", v);
      break;
    case "LIVE_STARTED":
      headline = tNow("notif.liveStarted", v);
      break;
    case "PAYMENT":
      headline = paymentCopy(w.title, w.body_preview).headline;
      break;
    case "MEETING_NOTES":
      // AI-11: the payload is ids only; the title is the event code.
      headline = tNow(w.title === "voice_memory.action_item.confirmed" ? "notif.meetingAction" : "notif.meetingReady", v);
      break;
    default: {
      if (w.title === DAILY_DIGEST) {
        // AI-5: ids and a date only; the digest text stays in Catch-up.
        headline = tNow("notif.dailyDigest", { count: dailyDigestPreview(w.body_preview).communities });
        break;
      }
      const copy = w.title ? SYSTEM_COPY[w.title] : undefined;
      headline = copy ? copy(community ?? tNow("notif.aCommunity"), who) : tNow("notif.accountUpdate");
    }
  }
  return {
    id: w.id, type: w.type, headline,
    preview:
      w.type === "LIVE_STARTED"
        ? w.title
        : w.type === "PAYMENT"
          ? paymentCopy(w.title, w.body_preview).detail
          : w.type === "MEETING_NOTES" || w.title === DAILY_DIGEST
            ? null
            : w.body_preview,
    actor, actorId: w.actor_user_id,
    paymentPurpose: w.type === "PAYMENT" ? (paymentPreview(w.body_preview).purpose ?? null) : null,
    digestDate: w.type === "SYSTEM" && w.title === DAILY_DIGEST ? dailyDigestPreview(w.body_preview).date : null,
    objectId: w.object_id,
    communityId: w.community_id, communityName: community, channelId: w.channel_id,
    systemCode: w.type === "SYSTEM" ? w.title : null,
    read: w.read, createdAt: w.created_at,
  };
}

export type DayGroup = { label: string; items: LiveNotification[] };

/** Today / Yesterday / This week / Earlier, newest first (input already sorted). */
export function groupByDay(items: LiveNotification[], now?: Date): DayGroup[] {
  // No clock read for an empty list: prerendered shells must stay deterministic.
  if (items.length === 0) return [];
  const start = new Date(now ?? Date.now());
  start.setHours(0, 0, 0, 0);
  const day = 86_400_000;
  const label = (iso: string) => {
    const t = new Date(iso).getTime();
    if (t >= start.getTime()) return tNow("notif.groups.today");
    if (t >= start.getTime() - day) return tNow("notif.groups.yesterday");
    if (t >= start.getTime() - 6 * day) return tNow("notif.groups.week");
    return tNow("notif.groups.earlier");
  };
  const out: DayGroup[] = [];
  for (const it of items) {
    const l = label(it.createdAt);
    const last = out[out.length - 1];
    if (last && last.label === l) last.items.push(it);
    else out.push({ label: l, items: [it] });
  }
  return out;
}

/** "3m", "2h", "Yesterday", "Mar 4". */
export function relativeTime(iso: string, now: Date = new Date()): string {
  const diff = Math.max(0, now.getTime() - new Date(iso).getTime());
  const m = Math.floor(diff / 60_000);
  if (m < 1) return tNow("notif.now");
  if (m < 60) return `${m}m`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h}h`;
  const d = Math.floor(h / 24);
  if (d < 7) return `${d}d`;
  return new Date(iso).toLocaleDateString(INTL_TAG[currentLocale()], { month: "short", day: "numeric", timeZone: currentTimeZone() });
}
