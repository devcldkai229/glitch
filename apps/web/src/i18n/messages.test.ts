import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { en } from "./messages/en.ts";
import { vi } from "./messages/vi.ts";

type Node = { [k: string]: string | Node };

function leaves(node: Node, prefix = ""): Map<string, string> {
  const out = new Map<string, string>();
  for (const [k, v] of Object.entries(node)) {
    const key = prefix ? `${prefix}.${k}` : k;
    if (typeof v === "string") out.set(key, v);
    else for (const [kk, vv] of leaves(v, key)) out.set(kk, vv);
  }
  return out;
}

const placeholders = (s: string) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort().join(",");

describe("messages", () => {
  const E = leaves(en as unknown as Node);
  const V = leaves(vi as unknown as Node);
  it("vi has exactly the English keys", () => {
    assert.deepEqual([...V.keys()].sort(), [...E.keys()].sort());
  });
  it("no empty messages", () => {
    for (const [k, v] of [...E, ...V]) assert.ok(v.trim().length > 0, k);
  });
  it("every translation keeps the same placeholders", () => {
    for (const [k, v] of E) assert.equal(placeholders(V.get(k) ?? ""), placeholders(v), k);
  });
});
