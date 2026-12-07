// Run: cd apps/web && node --test --experimental-strip-types src/lib/lens/flow.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { isGithubUrl, parseGlobs, parsePickFragment, safeReturnPath } from "./flow.ts";

const CH = "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b";
const TOKEN = "Abc_def-ghijklmnopqrstuvwxyz0123456789ABCDE";

test("only https github.com is a valid redirect target", () => {
  assert.ok(isGithubUrl("https://github.com/login/oauth/authorize?client_id=x&state=y"));
  assert.ok(isGithubUrl("https://github.com/apps/glitch-lens/installations/new"));
  assert.ok(!isGithubUrl("http://github.com/login"));
  assert.ok(!isGithubUrl("https://github.com.evil.example/login"));
  assert.ok(!isGithubUrl("https://evil.example/?github.com"));
  assert.ok(!isGithubUrl("https://user:pw@github.com/"));
  assert.ok(!isGithubUrl("https://github.com:8443/"));
  assert.ok(!isGithubUrl("javascript:alert(1)"));
  assert.ok(!isGithubUrl("not a url"));
});

test("return path stays inside /app", () => {
  assert.equal(safeReturnPath(`/app/communities/acme/channels/${CH}`), `/app/communities/acme/channels/${CH}`);
  assert.equal(safeReturnPath("//evil.example/app/"), null);
  assert.equal(safeReturnPath("https://evil.example/app/x"), null);
  assert.equal(safeReturnPath("/app/../login"), null);
  assert.equal(safeReturnPath("/app/x?next=//evil"), null);
  assert.equal(safeReturnPath("/login"), null);
  assert.equal(safeReturnPath(null), null);
});

test("pick fragment parses tokens and errors", () => {
  assert.deepEqual(parsePickFragment(`#pick=${TOKEN}&channel=${CH}`), { pick: TOKEN, channel: CH });
  assert.deepEqual(parsePickFragment("#error=invalid_state"), { error: "invalid_state" });
  assert.deepEqual(parsePickFragment("#error=<script>"), { error: "unavailable" });
  assert.equal(parsePickFragment(`#pick=short&channel=${CH}`), null);
  assert.equal(parsePickFragment(`#pick=${TOKEN}&channel=nope`), null);
  assert.equal(parsePickFragment(""), null);
});

test("globs are split, trimmed and capped at 10", () => {
  assert.deepEqual(parseGlobs("docs/**, src/*.go\n\n README.md "), ["docs/**", "src/*.go", "README.md"]);
  assert.equal(parseGlobs(Array.from({ length: 12 }, (_, i) => `d${i}/**`).join(",")).length, 10);
  assert.deepEqual(parseGlobs(""), []);
});
