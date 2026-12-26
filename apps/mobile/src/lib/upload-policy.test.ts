import { strict as assert } from "node:assert";
import { test } from "node:test";
import { attachmentType, formatBytes, safeFileName } from "./upload-policy.ts";

test("attachmentType trusts an allowed mime and falls back to the extension", () => {
  assert.equal(attachmentType("a.bin", "image/png"), "image/png");
  assert.equal(attachmentType("Photo.JPG", null), "image/jpeg");
  assert.equal(attachmentType("doc.pdf", "application/octet-stream"), "application/pdf");
  assert.equal(attachmentType("run.exe", "application/x-msdownload"), null);
  assert.equal(attachmentType("noext", ""), null);
});

test("safeFileName strips paths and never returns empty", () => {
  assert.equal(safeFileName("/data/user/0/cache/x.png", "image/png"), "x.png");
  assert.equal(safeFileName("C:\\a\\b.txt", "text/plain"), "b.txt");
  assert.equal(safeFileName("", "image/jpeg"), "file.jpg");
  assert.equal(safeFileName(undefined, "application/x-unknown"), "file.bin");
  assert.equal(safeFileName("a".repeat(300) + ".png", "image/png").length, 200);
});

test("formatBytes", () => {
  assert.equal(formatBytes(512), "512 B");
  assert.equal(formatBytes(1536), "1.5 KB");
  assert.equal(formatBytes(50 * 1024), "50 KB");
  assert.equal(formatBytes(3 * 1024 * 1024), "3.0 MB");
  assert.equal(formatBytes(-1), "");
});
