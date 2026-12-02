/**
 * Run: node --test --experimental-strip-types src/lib/messaging/bff-routes.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { collectProfileIds, filterQuery, matchMessagingRoute } from "./bff-routes.ts";

const C = "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b";
const M = "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5c";

describe("matchMessagingRoute", () => {
  it("allows the M1/M2 routes and maps them under /v1", () => {
    assert.deepEqual(matchMessagingRoute("GET", ["channels", C, "messages"]), {
      servicePath: `/v1/channels/${C}/messages`,
      shape: "items",
    });
    assert.equal(matchMessagingRoute("post", ["threads", C, "messages"])?.shape, "message");
    assert.equal(matchMessagingRoute("PUT", ["channels", C, "pins", M])?.shape, "none");
    assert.equal(matchMessagingRoute("POST", ["channels", C, "messages", M, "reports"])?.shape, "none");
    assert.equal(matchMessagingRoute("GET", ["communities", C, "reports"])?.shape, "reports");
    assert.equal(matchMessagingRoute("POST", ["reports", M, "resolve"])?.shape, "none");
    assert.equal(matchMessagingRoute("GET", ["reports", M]), null);
    assert.equal(matchMessagingRoute("PATCH", ["threads", C])?.shape, "thread");
    assert.equal(matchMessagingRoute("GET", ["channels", C, "messages", M, "revisions"])?.shape, "revisions");
  });

  it("re-encodes reaction keys and keeps @me literal", () => {
    const r = matchMessagingRoute("PUT", ["channels", C, "messages", M, "reactions", "👍", "@me"]);
    assert.equal(r?.servicePath, `/v1/channels/${C}/messages/${M}/reactions/%F0%9F%91%8D/@me`);
    const list = matchMessagingRoute("GET", ["channels", C, "messages", M, "reactions", "u:❤"]);
    assert.equal(list?.shape, "reactors");
    assert.equal(list?.servicePath, `/v1/channels/${C}/messages/${M}/reactions/u%3A%E2%9D%A4`);
  });

  it("proxies attachments and read states", () => {
    assert.equal(matchMessagingRoute("POST", ["channels", C, "uploads"])?.servicePath, `/v1/channels/${C}/uploads`);
    assert.equal(matchMessagingRoute("POST", ["uploads", M, "complete"])?.servicePath, `/v1/uploads/${M}/complete`);
    assert.equal(matchMessagingRoute("GET", ["attachments", M, "url"])?.servicePath, `/v1/attachments/${M}/url`);
    assert.equal(matchMessagingRoute("POST", ["read-states", "query"])?.servicePath, "/v1/read-states/query");
  });

  it("refuses everything outside the allowlist", () => {
    for (const [method, segs] of [
      ["GET", ["channels", "not-a-uuid", "messages"]],
      ["DELETE", ["channels", C, "messages"]], // wrong method
      ["GET", ["uploads", C, "complete"]], // complete is POST only
      ["GET", ["channels", C, "..", "internal"]],
      ["GET", ["channels", C, "messages", "a/b"]],
      ["GET", []],
      ["GET", ["read-states", "query"]],
      ["POST", ["uploads", "not-a-uuid", "complete"]],
    ] as const) {
      assert.equal(matchMessagingRoute(method, segs), null, `${method} ${segs.join("/")}`);
    }
  });
});

describe("filterQuery", () => {
  it("keeps only allowlisted, bounded params", () => {
    const q = new URLSearchParams("before_seq=9&limit=50&evil=1&cursor=" + "x".repeat(300));
    assert.equal(filterQuery(q), "?before_seq=9&limit=50");
    assert.equal(filterQuery(new URLSearchParams("")), "");
  });
});

describe("collectProfileIds", () => {
  it("collects authors, reply authors, pinners, reactors and editors once", () => {
    assert.deepEqual(
      collectProfileIds("items", {
        items: [
          { author_id: "a", reply_to: { author_id: "b" } },
          { author_id: "a", reply_to: null },
          { author_id: null },
        ],
      }).sort(),
      ["a", "b"],
    );
    assert.deepEqual(collectProfileIds("pins", { items: [{ message: { author_id: "a" }, pinned_by: "m" }] }).sort(), ["a", "m"]);
    assert.deepEqual(collectProfileIds("reports", { items: [{ message: { author_id: "a" }, resolved_by: "m", reporter_id: "x" }] }).sort(), ["a", "m"]);
    assert.deepEqual(collectProfileIds("reactors", { user_ids: ["x", "y", "x"] }), ["x", "y"]);
    assert.deepEqual(collectProfileIds("revisions", { items: [{ editor_id: "e" }, { editor_id: null }] }), ["e"]);
    assert.deepEqual(collectProfileIds("replies", { thread: { created_by: "c" }, items: [{ author_id: "a" }] }).sort(), ["a", "c"]);
    assert.deepEqual(collectProfileIds("none", { items: [{ author_id: "a" }] }), []);
    assert.deepEqual(collectProfileIds("items", null), []);
  });
});

describe("direct messages (GL-ADR-031)", () => {
  const id = "01a30000-0000-7000-8000-0000000000d1";
  it("allows the inbox routes only", () => {
    assert.equal(matchMessagingRoute("POST", ["dms"])?.shape, "dm");
    assert.equal(matchMessagingRoute("GET", ["dms"])?.shape, "dms");
    assert.equal(matchMessagingRoute("GET", ["dms", "unread"])?.shape, "none");
    assert.equal(matchMessagingRoute("GET", ["dms", id])?.servicePath, `/v1/dms/${id}`);
    assert.equal(matchMessagingRoute("DELETE", ["dms", id])?.shape, "none");
    assert.equal(matchMessagingRoute("PATCH", ["dms", id]), null);
    assert.equal(matchMessagingRoute("GET", ["dms", "not-a-uuid"]), null);
  });
  it("collects peers and last authors", () => {
    assert.deepEqual(
      collectProfileIds("dms", { items: [{ peer_user_id: "p", last_message: { author_id: "me" } }, { peer_user_id: "q" }] }).sort(),
      ["me", "p", "q"],
    );
    assert.deepEqual(collectProfileIds("dm", { peer_user_id: "p" }), ["p"]);
  });
});
