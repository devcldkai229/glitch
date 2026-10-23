import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { returningHomeDataset } from "@/data/home/home-fixtures";
import { searchHomeFixtures } from "@/lib/home/search-fixtures";

describe("searchHomeFixtures", () => {
  it("returns empty for blank query", () => {
    assert.equal(searchHomeFixtures(returningHomeDataset, "  ").length, 0);
  });

  it("finds communities by name", () => {
    const hits = searchHomeFixtures(returningHomeDataset, "workshop");
    assert.ok(hits.some((h) => h.kind === "community" && h.item.name === "The Workshop"));
  });

  it("finds conversations by channel", () => {
    const hits = searchHomeFixtures(returningHomeDataset, "build-in-public");
    assert.ok(
      hits.some(
        (h) => h.kind === "conversation" && h.item.channelName === "build-in-public",
      ),
    );
  });

  it("finds discover recommendations", () => {
    const hits = searchHomeFixtures(returningHomeDataset, "indie");
    assert.ok(
      hits.some(
        (h) => h.kind === "community" && h.item.name === "Indie Game Collective",
      ),
    );
  });
});
