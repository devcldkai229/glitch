/**
 * Run: node --test --experimental-strip-types src/lib/community/messaging-connection.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import {
  connectionBannerCopy,
  connectionBlocksHistory,
  connectionBlocksSend,
} from "./messaging-connection.ts";

describe("messaging-connection", () => {
  it("blocks send for reconnecting / catching up / offline / interrupted / revoked", () => {
    assert.equal(connectionBlocksSend("CONNECTED"), false);
    assert.equal(connectionBlocksSend("RECONNECTING"), true);
    assert.equal(connectionBlocksSend("CATCHING_UP"), true);
    assert.equal(connectionBlocksSend("OFFLINE"), true);
    assert.equal(connectionBlocksSend("SYNC_INTERRUPTED"), true);
    assert.equal(connectionBlocksSend("ACCESS_REVOKED"), true);
  });

  it("uses promptui4 offline / sync copy", () => {
    assert.match(
      connectionBannerCopy("OFFLINE")!.label,
      /You're offline/i,
    );
    assert.match(
      connectionBannerCopy("SYNC_INTERRUPTED")!.label,
      /Couldn't finish syncing/i,
    );
    assert.match(
      connectionBannerCopy("ACCESS_REVOKED")!.label,
      /no longer have access/i,
    );
  });

  it("blocks history for offline / interrupted / revoked", () => {
    assert.equal(connectionBlocksHistory("CONNECTED"), false);
    assert.equal(connectionBlocksHistory("OFFLINE"), true);
  });

  it("returns banner copy except when connected", () => {
    assert.equal(connectionBannerCopy("CONNECTED"), null);
    assert.equal(connectionBannerCopy("OFFLINE")?.showRetry, true);
    assert.equal(connectionBannerCopy("ACCESS_REVOKED")?.showRetry, false);
  });
});
