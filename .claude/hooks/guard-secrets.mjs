#!/usr/bin/env node
/**
 * PreToolUse guard for Write / Edit / MultiEdit.
 *
 * Blocks writing content that looks like a live credential, and blocks writing
 * Terraform state files. Placeholders such as `<app-client-id>` and the LocalStack
 * `test`/`test` keys are fine. Exit 2 blocks and shows stderr to Claude.
 *
 * Runtime: Node >= 18, no dependencies. Fails open on unreadable input.
 */
import { readFileSync } from "node:fs";
import { pathToFileURL } from "node:url";

export const SECRET_PATTERNS = [
  { name: "AWS access key ID", re: /\b(?:AKIA|ASIA)[0-9A-Z]{16}\b/ },
  {
    name: "AWS secret access key",
    re: /aws_secret_access_key\s*[:=]\s*["']?[A-Za-z0-9/+]{40}\b/i,
  },
  { name: "private key block", re: /-----BEGIN [A-Z ]*PRIVATE KEY-----/ },
  { name: "Google OAuth client secret", re: /\bGOCSPX-[A-Za-z0-9_-]{20,}/ },
  { name: "GitHub token", re: /\bgh[pousr]_[A-Za-z0-9]{36,}\b/ },
  { name: "Slack token", re: /\bxox[abprs]-[A-Za-z0-9-]{10,}/ },
  {
    name: "literal JWT",
    re: /\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}/,
  },
];

/** Collect the text a Write/Edit/MultiEdit call would put on disk. */
export function writtenText(toolInput) {
  if (!toolInput || typeof toolInput !== "object") return "";
  const parts = [toolInput.content, toolInput.new_string];
  if (Array.isArray(toolInput.edits)) {
    for (const e of toolInput.edits) parts.push(e?.new_string);
  }
  return parts.filter((p) => typeof p === "string").join("\n");
}

/** Returns a block reason, or null to allow. */
export function evaluate(toolInput) {
  const path = String(toolInput?.file_path ?? "");
  if (/\.tfstate(\.backup)?$/i.test(path)) {
    return "Terraform state files are never written by agents.";
  }
  const text = writtenText(toolInput);
  for (const p of SECRET_PATTERNS) {
    if (p.re.test(text)) {
      return `Content looks like a credential (${p.name}). Use a placeholder (<generate-locally-...>) or mint test material at runtime.`;
    }
  }
  return null;
}

function main() {
  let payload;
  try {
    payload = JSON.parse(readFileSync(0, "utf8"));
  } catch {
    process.exit(0);
  }
  const reason = evaluate(payload?.tool_input);
  if (reason) {
    process.stderr.write(
      `GLITCH secret guard blocked this write: ${reason}\nSee docs/security/secrets-handling.md.\n`,
    );
    process.exit(2);
  }
  process.exit(0);
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? "").href) {
  main();
}
