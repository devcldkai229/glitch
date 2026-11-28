/**
 * Run: node --test --experimental-strip-types src/lib/community/admin-settings.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import type { CommunityAdminMeta } from "../../data/community/types.ts";
import {
  applyDraftToMeta,
  draftFromMeta,
  isSettingsDirty,
  isStaleVersion,
  validateSettingsDraft,
} from "./admin-settings.ts";

const meta: CommunityAdminMeta = {
  communityId: "cw-signal-lab",
  name: "Signal Lab",
  slug: "signal-lab",
  description: "Ops workshop",
  visibility: "PUBLIC",
  joinPolicy: "OPEN",
  rules: ["Be kind"],
  coverImage: "/topics/tech.programming.webp",
  primaryLanguage: "vi",
  ownerUserId: "wm-owner-sl",
  version: 3,
  lifecycleState: "ACTIVE",
};

describe("admin-settings", () => {
  it("language change makes the draft dirty", () => {
    const draft = { ...draftFromMeta(meta), primaryLanguage: "en" };
    assert.equal(isSettingsDirty(draft, meta), true);
    assert.equal(isSettingsDirty(draftFromMeta(meta), meta), false);
  });

  it("draft dirty detection", () => {
    const draft = draftFromMeta(meta);
    assert.equal(isSettingsDirty(draft, meta), false);
    draft.name = "Signal Lab 2";
    assert.equal(isSettingsDirty(draft, meta), true);
  });

  it("stale version", () => {
    const draft = draftFromMeta(meta);
    assert.equal(isStaleVersion(draft, meta), false);
    assert.equal(
      isStaleVersion(draft, { ...meta, version: 4 }),
      true,
    );
  });

  it("validates name/slug", () => {
    const draft = draftFromMeta(meta);
    assert.equal(validateSettingsDraft(draft).ok, true);
    assert.equal(
      validateSettingsDraft({ ...draft, name: "x" }).ok,
      false,
    );
    assert.equal(
      validateSettingsDraft({ ...draft, slug: "a" }).ok,
      false,
    );
  });

  it("apply bumps version", () => {
    const draft = draftFromMeta(meta);
    draft.name = "Signal Lab X";
    const next = applyDraftToMeta(meta, draft);
    assert.equal(next.name, "Signal Lab X");
    assert.equal(next.version, 4);
  });
});
