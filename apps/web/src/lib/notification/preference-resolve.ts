/**
 * Deterministic CHANNEL > COMMUNITY > GLOBAL preference resolve (local preview).
 */

import type {
  DigestMode,
  EffectivePreference,
  NotificationPreference,
  QuietHours,
} from "@/data/notification/types";
import { NOTIFICATION_FIXTURE_NOW } from "@/lib/notification/group-by-date";

export const DEFAULT_PREFERENCE: Omit<
  EffectivePreference,
  "source" | "muted" | "label"
> = {
  muteUntil: null,
  mentionsOnly: false,
  deliverInApp: true,
  deliverEmail: false,
  quietHours: null,
  digestMode: "OFF",
};

function isMuted(muteUntil: string | null, now: Date): boolean {
  if (!muteUntil) return false;
  return new Date(muteUntil).getTime() > now.getTime();
}

function pickField<T>(
  channel: NotificationPreference | undefined,
  community: NotificationPreference | undefined,
  global: NotificationPreference | undefined,
  key: keyof NotificationPreference,
  fallback: T,
): { value: T; source: EffectivePreference["source"] } {
  if (channel && channel[key] !== undefined && channel[key] !== null) {
    // Boolean false / empty quietHours still count as explicit on the row.
    if (key === "quietHours" && channel.quietHours === null) {
      // fall through — null quiet hours on channel means inherit unless other fields exist
    } else {
      return { value: channel[key] as T, source: "CHANNEL" };
    }
  }
  if (community && community[key] !== undefined) {
    if (key === "quietHours" && community.quietHours === null) {
      // fall through
    } else {
      return { value: community[key] as T, source: "COMMUNITY" };
    }
  }
  if (global && global[key] !== undefined) {
    return { value: global[key] as T, source: "GLOBAL" };
  }
  return { value: fallback, source: "DEFAULT" };
}

/** Resolve effective prefs for a community/channel context. */
export function resolveEffectivePreference(
  prefs: NotificationPreference[],
  opts: {
    communityId?: string | null;
    channelId?: string | null;
    now?: Date;
    communityName?: string;
    channelName?: string;
  } = {},
): EffectivePreference {
  const now = opts.now ?? NOTIFICATION_FIXTURE_NOW;
  const global = prefs.find((p) => p.scopeType === "GLOBAL");
  const community =
    opts.communityId != null
      ? prefs.find(
          (p) =>
            p.scopeType === "COMMUNITY" && p.communityId === opts.communityId,
        )
      : undefined;
  const channel =
    opts.channelId != null && opts.communityId != null
      ? prefs.find(
          (p) =>
            p.scopeType === "CHANNEL" &&
            p.communityId === opts.communityId &&
            p.channelId === opts.channelId,
        )
      : undefined;

  // Mute: any applicable scope with mute_until > now wins (plan §4.2).
  const muteCandidates = [channel, community, global].filter(
    Boolean,
  ) as NotificationPreference[];
  let muteUntil: string | null = null;
  let muteSource: EffectivePreference["source"] = "DEFAULT";
  for (const row of muteCandidates) {
    if (row.muteUntil && isMuted(row.muteUntil, now)) {
      muteUntil = row.muteUntil;
      muteSource = row.scopeType;
      break;
    }
  }
  if (!muteUntil) {
    for (const row of muteCandidates) {
      if (row.muteUntil) {
        muteUntil = row.muteUntil;
        muteSource = row.scopeType;
        break;
      }
    }
  }

  const mentions = pickField(
    channel,
    community,
    global,
    "mentionsOnly",
    DEFAULT_PREFERENCE.mentionsOnly,
  );
  const inApp = pickField(
    channel,
    community,
    global,
    "deliverInApp",
    DEFAULT_PREFERENCE.deliverInApp,
  );
  const email = pickField(
    channel,
    community,
    global,
    "deliverEmail",
    DEFAULT_PREFERENCE.deliverEmail,
  );
  const quiet = pickField<QuietHours | null>(
    channel,
    community,
    global,
    "quietHours",
    DEFAULT_PREFERENCE.quietHours,
  );
  const digest = pickField<DigestMode>(
    channel,
    community,
    global,
    "digestMode",
    DEFAULT_PREFERENCE.digestMode,
  );

  const muted = isMuted(muteUntil, now);
  const source: EffectivePreference["source"] = muted
    ? muteSource
    : channel
      ? "CHANNEL"
      : community
        ? "COMMUNITY"
        : global
          ? "GLOBAL"
          : "DEFAULT";

  let label: string;
  if (muted) {
    label = formatMutedLabel(muteUntil!, opts.channelName, opts.communityName);
  } else if (channel) {
    label = opts.channelName
      ? `Customized for #${opts.channelName}`
      : "Customized for this channel";
  } else if (community) {
    label = opts.communityName
      ? `Customized for ${opts.communityName}`
      : "Customized for this community";
  } else if (global) {
    label = "Inherited from Global";
  } else {
    label = "Default (in-app on, email off)";
  }

  return {
    source,
    muteUntil,
    mentionsOnly: mentions.value,
    deliverInApp: inApp.value,
    deliverEmail: email.value,
    quietHours: quiet.value,
    digestMode: digest.value,
    muted,
    label,
  };
}

function formatMutedLabel(
  muteUntil: string,
  channelName?: string,
  communityName?: string,
): string {
  const when = new Date(muteUntil).toLocaleString("en-US", {
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
    timeZone: "UTC",
  });
  if (channelName) return `Muted #${channelName} until ${when} UTC`;
  if (communityName) return `Muted ${communityName} until ${when} UTC`;
  return `Muted until ${when} UTC`;
}

export function unreadCount(
  items: { readAt: string | null; state: string }[],
): number {
  return items.filter((n) => n.state !== "CANCELLED" && n.readAt == null)
    .length;
}

export function formatUnreadBadge(count: number): string | null {
  if (count <= 0) return null;
  if (count > 99) return "99+";
  return String(count);
}
