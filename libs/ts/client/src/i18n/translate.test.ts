import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { normalizeLocale } from "./config.ts";
import { interpolate, translate } from "./translate.ts";

const en = { a: { b: "Hello {name}" }, items_one: "{count} item", items_other: "{count} items", only: "English only" };
const vi = { a: { b: "Xin chào {name}" }, items_other: "{count} mục" };

describe("translate", () => {
  it("looks up nested keys and interpolates", () => {
    assert.equal(translate("vi", vi, en, "a.b", { name: "An" }), "Xin chào An");
    assert.equal(translate("en", en, en, "a.b", { name: "An" }), "Hello An");
  });
  it("falls back to English, then to the key", () => {
    assert.equal(translate("vi", vi, en, "only"), "English only");
    assert.equal(translate("vi", vi, en, "missing.key"), "missing.key");
    assert.equal(translate("vi", vi, en, "a"), "a"); // a branch is not a message
  });
  it("picks plural forms per locale", () => {
    assert.equal(translate("en", en, en, "items", { count: 1 }), "1 item");
    assert.equal(translate("en", en, en, "items", { count: 3 }), "3 items");
    // Vietnamese has one plural category ("other").
    assert.equal(translate("vi", vi, en, "items", { count: 1 }), "1 mục");
  });
  it("resolves keys that contain dots", () => {
    const d = { quota: { "community.owned_max": "Up to {limit}" } };
    assert.equal(translate("en", d, d, "quota.community.owned_max", { limit: 5 }), "Up to 5");
  });
  it("keeps unknown placeholders", () => {
    assert.equal(interpolate("{a} {b}", { a: 1 }), "1 {b}");
  });
});

describe("normalizeLocale", () => {
  it("maps profile values to supported locales, default English", () => {
    assert.equal(normalizeLocale("vi-VN"), "vi");
    assert.equal(normalizeLocale("en_US"), "en");
    assert.equal(normalizeLocale("fr"), "en");
    assert.equal(normalizeLocale(null), "en");
  });
});
