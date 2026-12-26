import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { moveRole, sortRoles } from "./role-order.ts";

const r = (id: string, priority: number, isDefault = false) => ({ id, priority, version: 7, isDefault });

describe("moveRole", () => {
  it("never sends @everyone", () => {
    const body = moveRole([r("a", 2), r("b", 1), r("every", 0, true)], "a", "down");
    assert.deepEqual(body, [
      { role_id: "b", priority: 2, version: 7 },
      { role_id: "a", priority: 1, version: 7 },
    ]);
  });
  it("separates roles created with the same priority", () => {
    const body = moveRole([r("a", 1), r("b", 1), r("c", 1), r("every", 0, true)], "c", "up")!;
    const got = new Map(body.map((x) => [x.role_id, x.priority]));
    // a stays on top, c passes b; b keeps priority 1 and is not sent.
    assert.deepEqual([got.get("a"), got.get("c"), got.get("b")], [3, 2, undefined]);
  });
  it("refuses to pass the ends or move @everyone", () => {
    const roles = [r("a", 2), r("b", 1), r("every", 0, true)];
    assert.equal(moveRole(roles, "a", "up"), null);
    assert.equal(moveRole(roles, "b", "down"), null);
    assert.equal(moveRole(roles, "every", "up"), null);
  });
  it("sorts @everyone last even on a tie", () => {
    assert.deepEqual(sortRoles([r("every", 0, true), r("z", 0)]).map((x) => x.id), ["z", "every"]);
  });
});
