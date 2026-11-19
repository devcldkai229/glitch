#!/usr/bin/env node
// Fails when a service's copy of a shared platform package differs from its
// source of truth in services/community. Services are independent Go
// modules, so these small packages are copied (repo convention) and kept
// identical here; .sonarcloud.properties leaves the copies out of CPD on
// that basis. Portable: runs on Windows and in Linux CI.
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(fileURLToPath(new URL(".", import.meta.url)), "..");
const groups = [
  { pkg: ["internal", "platform", "cachex"], copies: ["identity", "messaging", "notification", "subscription"] },
  { pkg: ["internal", "adapters", "outbound", "grpcx"], copies: ["messaging", "notification", "realtime", "subscription"] },
];

const norm = (s) => s.replace(/\r\n/g, "\n");
let failed = false;
const summary = [];
for (const { pkg, copies } of groups) {
  const source = join(root, "services", "community", ...pkg);
  const files = readdirSync(source).filter((f) => f.endsWith(".go"));
  for (const svc of copies) {
    const dir = join(root, "services", svc, ...pkg);
    if (!existsSync(dir)) continue;
    for (const f of files) {
      const p = join(dir, f);
      if (!existsSync(p) || norm(readFileSync(p, "utf8")) !== norm(readFileSync(join(source, f), "utf8"))) {
        console.error(`drift: services/${svc}/${pkg.join("/")}/${f} differs from services/community (copy it over)`);
        failed = true;
      }
    }
  }
  summary.push(`${pkg.at(-1)} (${files.length} files)`);
}
if (failed) process.exit(1);
console.log(`shared copies in sync: ${summary.join(", ")}`);
