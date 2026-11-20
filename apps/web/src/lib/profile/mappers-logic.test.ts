/**
 * Field-rename contracts Profile UI ↔ Identity DTOs (no path aliases).
 * Run: node --test --experimental-strip-types src/lib/profile/mappers-logic.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

function sessionItemToView(item: {
  id: string;
  device_label?: string | null;
  started_at: string;
  last_active_at?: string | null;
  session_status: string;
  current_session: boolean;
}) {
  return {
    id: item.id,
    deviceLabel: item.device_label || "Unknown device",
    startedAt: item.started_at,
    lastActivityAt: item.last_active_at || item.started_at,
    status: item.session_status,
    isCurrent: item.current_session,
  };
}

function blockListItemToView(item: {
  blocked_user_id: string;
  handle?: string;
  display_name?: string;
  created_at: string;
  expires_at?: string | null;
  reason_code?: string | null;
}) {
  return {
    id: item.blocked_user_id,
    displayName: item.display_name || item.handle || "Unknown",
    handle: item.handle || "unknown",
    blockedAt: item.created_at,
    expiresAt: item.expires_at ?? null,
    reason_code: item.reason_code || "USER_CHOICE",
  };
}

function identityPatchFromView(identity: {
  displayName: string;
  handle: string;
  bio: string;
  locale: string;
  timezone: string;
  visibility: string;
}) {
  return {
    display_name: identity.displayName,
    handle: identity.handle,
    bio: identity.bio,
    locale: identity.locale,
    timezone: identity.timezone,
    profile_visibility: identity.visibility,
  };
}

describe("profile ↔ identity DTO mapping", () => {
  it("maps session snake_case to UI camelCase", () => {
    const view = sessionItemToView({
      id: "s1",
      device_label: "Chrome on Windows",
      started_at: "2026-01-01T00:00:00Z",
      last_active_at: "2026-01-02T00:00:00Z",
      session_status: "ACTIVE",
      current_session: true,
    });
    assert.equal(view.deviceLabel, "Chrome on Windows");
    assert.equal(view.lastActivityAt, "2026-01-02T00:00:00Z");
    assert.equal(view.isCurrent, true);
    assert.equal(view.status, "ACTIVE");
  });

  it("uses blocked_user_id as the UI blocked user id", () => {
    const view = blockListItemToView({
      blocked_user_id: "01900000-0000-7000-8000-000000000002",
      handle: "jordanhale",
      display_name: "Jordan Hale",
      created_at: "2026-09-02T14:20:00Z",
      expires_at: null,
      reason_code: "USER_CHOICE",
    });
    assert.equal(view.id, "01900000-0000-7000-8000-000000000002");
    assert.equal(view.blockedAt, "2026-09-02T14:20:00Z");
  });

  it("sends profile_visibility in the PATCH body", () => {
    const body = identityPatchFromView({
      displayName: "Alex",
      handle: "alex",
      bio: "hi",
      locale: "en",
      timezone: "UTC",
      visibility: "PRIVATE",
    });
    assert.equal(body.profile_visibility, "PRIVATE");
    assert.equal(body.display_name, "Alex");
  });
});
