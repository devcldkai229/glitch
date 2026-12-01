#!/usr/bin/env node
// Fails when a service's copy of a shared platform package differs from its
// source of truth in services/community. Services are independent Go
// modules, so these small packages are copied (repo convention) and kept
// identical here. Portable: runs on Windows and in Linux CI.
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(fileURLToPath(new URL(".", import.meta.url)), "..");
const groups = [
  { pkg: ["internal", "platform", "cachex"], copies: ["identity", "messaging", "notification", "subscription"] },
  { pkg: ["internal", "adapters", "outbound", "grpcx"], copies: ["messaging", "notification", "realtime", "subscription"] },
  // Sentinel errors live in each service's errors.go; only resolver.go is shared.
  {
    pkg: ["internal", "adapters", "outbound", "identityclient"],
    only: ["resolver.go"],
    copies: ["messaging", "notification", "realtime", "subscription"],
  },
  // Observability baseline (GL-ADR-049); source of truth in commerce.
  { pkg: ["internal", "platform", "obs"], source: "commerce", copies: ["broadcast"] },
];

// Copies differ only in their own module path (generated-code imports).
const norm = (s, svc = "community") =>
  s.replace(/\r\n/g, "\n").replaceAll(`/services/${svc}/`, "/services/community/");
let failed = false;
const summary = [];
for (const { pkg, copies, only, source: from = "community" } of groups) {
  const source = join(root, "services", from, ...pkg);
  const files = only ?? readdirSync(source).filter((f) => f.endsWith(".go"));
  for (const svc of copies) {
    const dir = join(root, "services", svc, ...pkg);
    if (!existsSync(dir)) continue;
    for (const f of files) {
      const p = join(dir, f);
      if (!existsSync(p) || norm(readFileSync(p, "utf8"), svc) !== norm(readFileSync(join(source, f), "utf8"), from)) {
        console.error(`drift: services/${svc}/${pkg.join("/")}/${f} differs from services/${from} (copy it over)`);
        failed = true;
      }
    }
  }
  summary.push(`${pkg.at(-1)} (${files.length} files)`);
}
if (failed) process.exit(1);
console.log(`shared copies in sync: ${summary.join(", ")}`);
