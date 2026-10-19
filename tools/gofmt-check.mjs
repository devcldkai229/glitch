#!/usr/bin/env node
/**
 * Fail if any Go file in cwd needs gofmt.
 * Portable across Linux CI and Windows developer machines.
 */
import { execFileSync } from "node:child_process";

let out = "";
try {
  out = execFileSync("gofmt", ["-l", "."], {
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"],
  });
} catch (err) {
  console.error(err.stderr || err.message);
  process.exit(1);
}

const files = out
  .split(/\r?\n/)
  .map((l) => l.trim())
  .filter(Boolean);

if (files.length > 0) {
  console.error("gofmt needed on:");
  for (const f of files) console.error(f);
  process.exit(1);
}
