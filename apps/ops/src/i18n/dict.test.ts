import assert from "node:assert/strict";
import { globSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

import { ACTIONS, ROLES } from "../lib/actions.ts";
import { DICT } from "./dict.ts";

const root = new URL("../", import.meta.url);

test("every string has both languages and the same placeholders", () => {
  const holes = (s: string) => [...s.matchAll(/\{\w+\}/g)].map(String).sort();
  for (const [k, [vi, en]] of Object.entries(DICT)) {
    assert.ok(vi && en, k);
    assert.deepEqual(holes(vi), holes(en), k);
  }
});

test("every literal key the screens use exists", () => {
  for (const file of globSync("**/*.tsx", { cwd: fileURLToPath(root) })) {
    const src = readFileSync(new URL(file.replaceAll("\\", "/"), root), "utf8");
    for (const [, key] of src.matchAll(/\bt\("([^"]+)"/g)) assert.ok(key in DICT, `${file}: ${key}`);
    for (const [, a, b] of src.matchAll(/\bt\([^()"]*\? "([^"]+)" : "([^"]+)"/g)) for (const key of [a, b]) assert.ok(key in DICT, `${file}: ${key}`);
    for (const [, list] of src.matchAll(/(?:fields|cols)=\{\[([^\]]*)\]/g))
      for (const [, f] of list.matchAll(/(?<![:=(/`] ?)"([a-z_0-9]+)"/g)) assert.ok(`f.${f}` in DICT, `${file}: f.${f}`);
  }
});

test("every action, its fields and its options are named", () => {
  for (const [name, spec] of Object.entries(ACTIONS)) {
    assert.ok(`a.${name}` in DICT, name);
    for (const f of spec.fields ?? []) {
      assert.ok(`f.${f.name}` in DICT, `${name}: ${f.name}`);
      if (f.name !== "service") for (const o of f.options ?? []) assert.ok(`s.${o}` in DICT, `${name}: ${o}`);
    }
  }
  for (const r of ROLES) assert.ok(`role.${r}` in DICT, r);
});

test("every reason code of the catalogue is named", () => {
  const go = readFileSync(new URL("../../../../libs/go/platform/opsauth/catalog_gen.go", import.meta.url), "utf8");
  const codes = [...go.match(/reasonCodes = \[\]string\{([^}]+)\}/)![1].matchAll(/"(\w+)"/g)];
  assert.ok(codes.length > 0);
  for (const [, r] of codes) assert.ok(`r.${r}` in DICT, r);
});
