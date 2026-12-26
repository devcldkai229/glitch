#!/usr/bin/env node
/**
 * Architecture fitness functions (GL-ADR-052). Fails CI when a change breaks
 * a boundary the ADRs promise:
 *
 *   1. bounded contexts: a service never imports another service's code;
 *   2. domain purity: internal/domain imports no infrastructure (database,
 *      HTTP, AWS, Redis) and no application / adapter package;
 *   3. layering: internal/application never imports inbound adapters, and
 *      imports outbound adapters only where tools/arch-baseline.json already
 *      records it (DRIFT-11: new code uses ports, the baseline only shrinks);
 *   4. data ownership: a service's SQL never names another service's schema
 *      (FROM / JOIN / INTO / UPDATE / TABLE / REFERENCES <schema>.);
 *   5. wiring: every Go service is in tools/ci-affected.mjs and in the
 *      tools/services.ps1 catalogue (DRIFT-05);
 *   6. the shared module libs/go/platform imports no service;
 *   7. local ports: every loopback port a Go binary binds by default
 *      (metrics, gRPC, HTTP) is bound by one binary only (a metrics server
 *      once took Identity's and Community's gRPC ports).
 *   8. edge isolation (DRIFT-15): a service that serves /internal/* routes
 *      and is routed by Traefik under /<svc> has a router that denies
 *      /<svc>/internal (or the whole /<svc> prefix) at the edge.
 *
 *   node tools/arch-check.mjs                  # check
 *   node tools/arch-check.mjs --write-baseline # record today's DRIFT-11 imports
 */
import { existsSync, readdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(fileURLToPath(new URL(".", import.meta.url)), "..");
const MOD = "github.com/devcldkai229/glitch/";
const SCHEMAS = ["identity", "community", "messaging", "notification", "subscription", "media", "cosmetics", "publishing", "broadcast", "commerce", "search", "interpreter", "voice_memory", "qa", "catchup", "lens", "moderation"];
const DOMAIN_BANNED = [/^gorm\.io\//, /^github\.com\/jackc\/pgx/, /^net\/http$/, /^github\.com\/aws\//, /^github\.com\/redis\//, /\/internal\/(adapters|application)\//];
const baselineFile = join(root, "tools", "arch-baseline.json");

const rel = (p) => relative(root, p).split(sep).join("/");
function walk(dir, ext) {
  if (!existsSync(dir)) return [];
  const out = [];
  for (const name of readdirSync(dir)) {
    if (name === "node_modules" || name === "bin" || name === "gen") continue;
    const p = join(dir, name);
    if (statSync(p).isDirectory()) out.push(...walk(p, ext));
    else if (ext.some((e) => name.endsWith(e))) out.push(p);
  }
  return out;
}
function imports(src) {
  const out = [];
  const block = src.match(/^import \(([\s\S]*?)^\)/m);
  const lines = block ? block[1].split("\n") : (src.match(/^import\s+.*$/gm) ?? []);
  for (const l of lines) {
    const m = l.match(/"([^"]+)"/);
    if (m) out.push(m[1]);
  }
  return out;
}

const services = readdirSync(join(root, "services")).filter((s) => existsSync(join(root, "services", s, "go.mod")));
const errors = [];
const outboundUses = [];

for (const svc of services) {
  for (const f of walk(join(root, "services", svc), [".go"])) {
    const src = readFileSync(f, "utf8");
    const path = rel(f);
    const imps = imports(src);
    for (const imp of imps) {
      const other = imp.match(new RegExp(`^${MOD.replace(/\./g, "\\.")}services/([^/]+)/`));
      if (other && other[1] !== svc) errors.push(`[contexts] ${path} imports ${imp}`);
    }
    if (path.includes("/internal/domain/")) {
      for (const imp of imps) if (DOMAIN_BANNED.some((re) => re.test(imp))) errors.push(`[domain] ${path} imports ${imp}`);
    }
    if (path.includes("/internal/application/") && !path.endsWith("_test.go")) {
      for (const imp of imps) {
        if (imp.includes("/internal/adapters/inbound/")) errors.push(`[layers] ${path} imports inbound ${imp}`);
        if (imp.includes("/internal/adapters/outbound/")) outboundUses.push(`${path} -> ${imp.slice(imp.indexOf("internal/"))}`);
      }
    }
    if (!path.endsWith("_test.go")) {
      for (const m of src.matchAll(/\b(?:FROM|JOIN|INTO|UPDATE|TABLE|REFERENCES)\s+"?([a-z_]+)"?\."?[a-z_]+/gi)) {
        const schema = m[1].toLowerCase();
        if (SCHEMAS.includes(schema) && schema !== svc) errors.push(`[data] ${path} uses schema ${schema} (${m[0].trim()})`);
      }
    }
  }
  for (const f of walk(join(root, "services", svc, "migrations"), [".sql"])) {
    for (const m of readFileSync(f, "utf8").matchAll(/\b(?:FROM|JOIN|INTO|UPDATE|TABLE|REFERENCES|ON)\s+"?([a-z_]+)"?\."?[a-z_]+/gi)) {
      const schema = m[1].toLowerCase();
      if (SCHEMAS.includes(schema) && schema !== svc) errors.push(`[data] ${rel(f)} uses schema ${schema}`);
    }
  }
}

for (const f of walk(join(root, "libs", "go"), [".go"])) {
  for (const imp of imports(readFileSync(f, "utf8"))) if (imp.startsWith(`${MOD}services/`)) errors.push(`[platform] ${rel(f)} imports ${imp}`);
}

// Default loopback ports bound by each binary (cmd/<unit>): obs.ServeMetrics
// literals and GRPC_PORT / *_PORT env defaults. Two binaries on one port means
// one of them silently fails to serve.
const owners = new Map();
for (const svc of services) {
  for (const f of walk(join(root, "services", svc, "cmd"), [".go"])) {
    if (f.endsWith("_test.go")) continue;
    const unit = `${svc}/${rel(f).split("/")[3]}`;
    const src = readFileSync(f, "utf8");
    const ports = [
      ...[...src.matchAll(/ServeMetrics\([^,]+,\s*"127\.0\.0\.1:(\d+)"\)/g)].map((m) => m[1]),
      ...[...src.matchAll(/"GRPC_PORT",\s*"(\d+)"/g)].map((m) => m[1]),
    ];
    for (const [i, port] of ports.entries()) {
      const list = owners.get(port) ?? [];
      list.push(`${unit}#${i}`);
      owners.set(port, list);
    }
  }
}
for (const [port, list] of owners) {
  if (list.length > 1) errors.push(`[ports] 127.0.0.1:${port} is bound twice: ${list.map((u) => u.split("#")[0]).sort().join(", ")}`);
}

const affected = readFileSync(join(root, "tools", "ci-affected.mjs"), "utf8");
const catalogue = readFileSync(join(root, "tools", "services.ps1"), "utf8");
for (const svc of services) {
  if (!affected.includes(`"${svc}"`)) errors.push(`[wiring] ${svc} is missing from tools/ci-affected.mjs GO_PROJECTS (CI would skip it)`);
  if (!catalogue.includes(`Name = "${svc}"`)) errors.push(`[wiring] ${svc} is missing from tools/services.ps1`);
}

// Edge isolation (DRIFT-15): internal routes are never reachable through Traefik.
{
  const routes = readFileSync(join(root, "deploy", "gateway", "dynamic", "routes.yml"), "utf8").split(/\r?\n/);
  const routers = [];
  let cur = null;
  for (const line of routes) {
    const name = line.match(/^ {4}([a-z0-9-]+):\s*$/);
    if (name) routers.push((cur = { name: name[1], rule: "", mw: "" }));
    else if (cur && /^ {6}rule:/.test(line)) cur.rule = line;
    else if (cur && /^ {6}middlewares:/.test(line)) cur.mw = line;
  }
  const denied = (prefix) =>
    routers.some((r) => r.mw.includes("glitch-deny-edge") && (r.rule.includes(`PathPrefix(\`/${prefix}/internal\`)`) || r.rule.includes(`PathPrefix(\`/${prefix}\`)`)));
  for (const svc of services) {
    const routed = routers.some((r) => r.rule.includes(`PathPrefix(\`/${svc}`));
    if (!routed) continue;
    const internal = walk(join(root, "services", svc, "internal", "adapters", "inbound"), [".go"])
      .filter((f) => !f.endsWith("_test.go"))
      .some((f) => /"(GET|POST|PUT|PATCH|DELETE) \/internal\//.test(readFileSync(f, "utf8")));
    if (internal && !denied(svc)) errors.push(`[edge] ${svc} serves /internal/* but deploy/gateway/dynamic/routes.yml does not deny /${svc}/internal (DRIFT-15)`);
  }
  // Ops routes (GL-ADR-068) are reachable only from the ops BFF: one router
  // denies /<svc>/ops* for every service at the edge.
  const opsDenied = routers.some((r) => r.mw.includes("glitch-deny-edge") && r.rule.includes("PathRegexp(`^/[a-z0-9-]+/ops(/|$)`)"));
  for (const svc of services) {
    const ops = walk(join(root, "services", svc, "internal", "adapters", "inbound"), [".go"])
      .filter((f) => !f.endsWith("_test.go"))
      .some((f) => /"(GET|POST|PUT|PATCH|DELETE) \/ops\//.test(readFileSync(f, "utf8")));
    if (ops && !opsDenied) errors.push(`[edge] ${svc} serves /ops/* but deploy/gateway/dynamic/routes.yml has no ops-edge-block (GL-ADR-068)`);
  }
}

// Layering baseline (DRIFT-11): only existing application → outbound imports.
const uses = [...new Set(outboundUses)].sort();
if (process.argv.includes("--write-baseline")) {
  writeFileSync(baselineFile, JSON.stringify({ note: "DRIFT-11: application packages importing outbound adapters. Only shrink this list.", allowed: uses }, null, 2) + "\n");
  console.log(`baseline written: ${uses.length} imports`);
} else {
  const allowed = new Set(existsSync(baselineFile) ? JSON.parse(readFileSync(baselineFile, "utf8")).allowed : []);
  for (const u of uses) if (!allowed.has(u)) errors.push(`[layers] new application -> outbound import (use a port): ${u}`);
  const fixed = [...allowed].filter((u) => !uses.includes(u)).length;
  if (fixed) console.log(`layers: ${fixed} baseline import(s) are gone — remove them from tools/arch-baseline.json`);
}

if (errors.length) {
  for (const e of errors) console.error(e);
  console.error(`\n${errors.length} architecture violation(s)`);
  process.exit(1);
}
console.log(`architecture ok: ${services.length} services, ${uses.length} baseline layering imports`);
