#!/usr/bin/env node
// Fails when a service's copy of internal/platform/cachex differs from the
// source of truth (services/community). Services are independent Go modules,
// so the cache layer is copied (repo convention) and kept identical here.
// Portable: runs on Windows and in Linux CI.
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(fileURLToPath(new URL(".", import.meta.url)), "..");
const source = join(root, "services", "community", "internal", "platform", "cachex");
const copies = ["identity", "messaging", "notification", "subscription"];

const norm = (s) => s.replace(/\r\n/g, "\n");
const files = readdirSync(source).filter((f) => f.endsWith(".go"));
let failed = false;
for (const svc of copies) {
  const dir = join(root, "services", svc, "internal", "platform", "cachex");
  if (!existsSync(dir)) continue;
  for (const f of files) {
    const p = join(dir, f);
    if (!existsSync(p) || norm(readFileSync(p, "utf8")) !== norm(readFileSync(join(source, f), "utf8"))) {
      console.error(`cachex drift: services/${svc}/internal/platform/cachex/${f} differs from services/community (copy it over)`);
      failed = true;
    }
  }
}
if (failed) process.exit(1);
console.log(`cachex copies in sync (${files.length} files)`);
