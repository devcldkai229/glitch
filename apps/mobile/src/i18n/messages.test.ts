import { test } from "node:test";
import assert from "node:assert/strict";
import en from "./en.ts";
import vi from "./vi.ts";

type Tree = { [k: string]: string | Tree };

function leaves(t: Tree, prefix = ""): string[] {
  return Object.entries(t).flatMap(([k, v]) => (typeof v === "string" ? [`${prefix}${k}`] : leaves(v, `${prefix}${k}.`)));
}

test("vi has exactly the keys of en", () => {
  assert.deepEqual(leaves(vi as Tree).sort(), leaves(en as Tree).sort());
});

test("placeholders match between locales", () => {
  const ph = (s: string) => (s.match(/\{\w+\}/g) ?? []).sort().join(",");
  const get = (t: Tree, path: string) => path.split(".").reduce<string | Tree>((n, k) => (n as Tree)[k]!, t) as string;
  for (const key of leaves(en as Tree)) {
    assert.equal(ph(get(vi as Tree, key)), ph(get(en as Tree, key)), key);
  }
});
