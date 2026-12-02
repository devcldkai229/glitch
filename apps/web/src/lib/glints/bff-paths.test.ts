import assert from "node:assert/strict";
import test from "node:test";

import { glintQuery, matchGlintRead } from "./bff-paths.ts";

const ID = "01a223c7-e311-7bb5-84fd-2444b5a4361b";

test("Glint reads: only the listed surfaces, never writes or internal routes", () => {
  assert.equal(matchGlintRead("flow"), "page");
  assert.equal(matchGlintRead(`users/${ID}/glints`), "page");
  assert.equal(matchGlintRead(`communities/${ID}/categories/${ID}/glints`), "page");
  assert.equal(matchGlintRead(`glints/${ID}`), "detail");
  assert.equal(matchGlintRead(`glints/${ID}/comments`), "comments");
  assert.equal(matchGlintRead("internal/v1/x"), null);
  assert.equal(matchGlintRead(`glints/${ID}/../../internal`), null);
  assert.equal(matchGlintRead("users/not-a-uuid/glints"), null);
  assert.equal(matchGlintRead("uploads"), null);
  assert.equal(matchGlintRead(`glints/${ID}/relays`), "page");
  assert.equal(matchGlintRead(`collections/${ID}`), "collection");
  assert.equal(matchGlintRead(`users/${ID}/collections`), "collections");
  assert.equal(matchGlintRead("me/collections"), "collections");
  assert.equal(matchGlintRead(`collections/${ID}/items`), null);
});

test("Glint query: bounded limit, safe cursor, unknown keys dropped", () => {
  assert.equal(glintQuery(new URLSearchParams("limit=20&cursor=abc_-1&x=1")), "?limit=20&cursor=abc_-1");
  assert.equal(glintQuery(new URLSearchParams("limit=999&cursor=a%20b")), "");
  assert.equal(glintQuery(new URLSearchParams(`parent=${ID}&state=draft,published`)), `?state=draft%2Cpublished&parent=${ID}`);
  assert.equal(glintQuery(new URLSearchParams("mode=trending&limit=10")), "?limit=10&mode=trending");
  assert.equal(glintQuery(new URLSearchParams("mode=../internal")), "");
});
