#!/usr/bin/env node
/**
 * PostToolUse check for Write / Edit / MultiEdit on a single .go file.
 *
 * Runs `gofmt -l <file>` (same check as the Nx `lint` target via
 * tools/gofmt-check.mjs) and reports — it never rewrites the file. Exit 2 feeds
 * the message back to Claude; the edit itself has already happened.
 *
 * Runtime: Node >= 18 and gofmt on PATH. Silently skips when gofmt is missing.
 */
import { execFileSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { pathToFileURL } from "node:url";

function main() {
  let payload;
  try {
    payload = JSON.parse(readFileSync(0, "utf8"));
  } catch {
    process.exit(0);
  }
  const file = String(payload?.tool_input?.file_path ?? "");
  if (!file.endsWith(".go") || !existsSync(file)) process.exit(0);

  let out = "";
  try {
    out = execFileSync("gofmt", ["-l", file], {
      encoding: "utf8",
      stdio: ["ignore", "pipe", "pipe"],
      timeout: 15_000,
    });
  } catch (err) {
    if (err?.code === "ENOENT") process.exit(0);
    // gofmt reports syntax errors on stderr — surface them.
    process.stderr.write(`gofmt failed on ${file}:\n${err?.stderr ?? err?.message}\n`);
    process.exit(2);
  }
  if (out.trim()) {
    process.stderr.write(
      `gofmt: ${file} is not formatted. Run: gofmt -w "${file}" (CI lint target fails otherwise).\n`,
    );
    process.exit(2);
  }
  process.exit(0);
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? "").href) {
  main();
}
