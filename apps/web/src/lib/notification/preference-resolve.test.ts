/**
 * Run: node --test --experimental-strip-types src/lib/notification/preference-resolve.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import type { NotificationPreference } from "../../data/notification/types.ts";
import {
  formatUnreadBadge,
  resolveEffectivePreference,
  unreadCount,
} from "./preference-resolve.ts";

function pref(
  partial: Partial<NotificationPreference> &
    Pick<NotificationPreference, "id" | "scopeType">,
): NotificationPreference {
  return {
    communityId: null,
    channelId: null,
    muteUntil: null,
    mentionsOnly: false,
    deliverInApp: true,
    deliverEmail: false,
    quietHours: null,
    digestMode: "OFF",
    version: 1,
    ...partial,
  };
}

describe("preference-resolve", () => {
  it("defaults to in-app on, email off", () => {
    const e = resolveEffectivePreference([]);
    assert.equal(e.deliverInApp, true);
    assert.equal(e.deliverEmail, false);
    assert.equal(e.source, "DEFAULT");
  });

  it("CHANNEL overrides COMMUNITY and GLOBAL", () => {
    const prefs = [
      pref({
        id: "g",
        scopeType: "GLOBAL",
        mentionsOnly: false,
        deliverEmail: false,
      }),
      pref({
        id: "c",
        scopeType: "COMMUNITY",
        communityId: "cw-a",
        mentionsOnly: true,
        deliverEmail: true,
      }),
      pref({
        id: "ch",
        scopeType: "CHANNEL",
        communityId: "cw-a",
        channelId: "ch-1",
        mentionsOnly: false,
        deliverInApp: false,
      }),
    ];
    const e = resolveEffectivePreference(prefs, {
      communityId: "cw-a",
      channelId: "ch-1",
      channelName: "general",
    });
    assert.equal(e.mentionsOnly, false);
    assert.equal(e.deliverInApp, false);
    assert.equal(e.source, "CHANNEL");
    assert.match(e.label, /Customized for #general/);
  });

  it("mute_until on community marks muted", () => {
    const now = new Date("2026-11-03T12:00:00.000Z");
    const e = resolveEffectivePreference(
      [
        pref({
          id: "c",
          scopeType: "COMMUNITY",
          communityId: "cw-a",
          muteUntil: "2026-11-04T00:00:00.000Z",
        }),
      ],
      { communityId: "cw-a", communityName: "Pixel Forge", now },
    );
    assert.equal(e.muted, true);
    assert.match(e.label, /Muted Pixel Forge/);
  });

  it("unreadCount ignores cancelled and read", () => {
    assert.equal(
      unreadCount([
        { readAt: null, state: "PENDING" },
        { readAt: "x", state: "READ" },
        { readAt: null, state: "CANCELLED" },
      ]),
      1,
    );
    assert.equal(formatUnreadBadge(0), null);
    assert.equal(formatUnreadBadge(12), "12");
    assert.equal(formatUnreadBadge(100), "99+");
  });
});
