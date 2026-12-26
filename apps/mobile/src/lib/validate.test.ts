import { strict as assert } from "node:assert";
import { test } from "node:test";
import { cleanCode, emailOk, handleOk, inviteCode, passwordProblem } from "./validate.ts";

test("passwordProblem follows the web policy", () => {
  assert.equal(passwordProblem("short1A"), "account.errors.passwordLength");
  assert.equal(passwordProblem("ALLUPPERCASE123"), "account.errors.passwordLower");
  assert.equal(passwordProblem("alllowercase123"), "account.errors.passwordUpper");
  assert.equal(passwordProblem("NoDigitsHereAtAll"), "account.errors.passwordNumber");
  assert.equal(passwordProblem("Good-Password-2026"), null);
});

test("emailOk and handleOk", () => {
  assert.ok(emailOk(" a@b.co "));
  assert.ok(!emailOk("a@b"));
  assert.ok(handleOk("kai_99"));
  assert.ok(handleOk("Đức"));
  assert.ok(!handleOk("ab"));
  assert.ok(!handleOk("has space"));
  assert.ok(!handleOk("a".repeat(33)));
});

test("cleanCode drops spaces", () => {
  assert.equal(cleanCode(" 123 456 "), "123456");
});

test("inviteCode reads a bare code or a link", () => {
  assert.equal(inviteCode("Ab12cd"), "Ab12cd");
  assert.equal(inviteCode("https://glitch.app/invite/Ab12cd"), "Ab12cd");
  assert.equal(inviteCode(" http://localhost:3000/i/xy_9-Z/ "), "xy_9-Z");
  assert.equal(inviteCode("not a code"), null);
  assert.equal(inviteCode("abc"), null);
});
