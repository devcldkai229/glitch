/**
 * Run: node --test --experimental-strip-types src/lib/community/channel-tree.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { initialWorkspaceBundle } from "../../data/community/workspace-fixtures.ts";
import {
  buildVisibleTree,
  findChannel,
  overviewEntryPoints,
} from "./channel-tree.ts";
import { canViewChannel } from "./permissions.ts";

describe("buildVisibleTree", () => {
  it("omits private ops for members on Signal Lab", () => {
    const bundle = initialWorkspaceBundle("cw-signal-lab");
    assert.ok(bundle);
    const memberTree = buildVisibleTree(bundle, (ch) =>
      canViewChannel("member", ch),
    );
    const ids = memberTree.flatMap((g) => g.channels.map((c) => c.id));
    assert.equal(ids.includes("ch-sl-ops"), false);

    const modTree = buildVisibleTree(bundle, (ch) =>
      canViewChannel("moderator", ch),
    );
    const modIds = modTree.flatMap((g) => g.channels.map((c) => c.id));
    assert.equal(modIds.includes("ch-sl-ops"), true);
  });

  it("findChannel returns undefined for unauthorized private", () => {
    const bundle = initialWorkspaceBundle("cw-signal-lab");
    assert.ok(bundle);
    assert.equal(
      findChannel(bundle, "ch-sl-ops", (ch) => canViewChannel("member", ch)),
      undefined,
    );
    assert.ok(
      findChannel(bundle, "ch-sl-ops", (ch) => canViewChannel("owner", ch)),
    );
  });

  it("overview entry points resolve general", () => {
    const bundle = initialWorkspaceBundle("cw-signal-lab");
    assert.ok(bundle);
    const entries = overviewEntryPoints(bundle, (ch) =>
      canViewChannel("member", ch),
    );
    assert.equal(entries.general?.slug, "general");
    assert.equal(entries.announcements?.channelType, "ANNOUNCEMENT");
  });
});
