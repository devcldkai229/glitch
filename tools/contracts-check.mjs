#!/usr/bin/env node
/**
 * Contract drift check (GL-ADR-052). For every service with an OpenAPI file
 * in contracts/openapi/<service>.yaml, the public routes registered in Go
 * (`"METHOD /v1/..."` patterns in internal/adapters/inbound/http and cmd/api)
 * must equal the operations documented in the spec — no undocumented route,
 * no documented route that does not exist. /internal and /health routes are
 * not public contracts and are ignored. Also checks that every AsyncAPI
 * channel names an event type some outbox actually writes.
 *
 *   node tools/contracts-check.mjs
 *
 * Portable (CI runs it on Linux): no dependencies, a line-based reader of the
 * OpenAPI `paths:` block (two-space indent, as the spec files are written).
 */
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(fileURLToPath(new URL(".", import.meta.url)), "..");
const METHODS = ["get", "post", "put", "patch", "delete"];

function goFiles(dir) {
  if (!existsSync(dir)) return [];
  const out = [];
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) out.push(...goFiles(p));
    else if (name.endsWith(".go") && !name.endsWith("_test.go")) out.push(p);
  }
  return out;
}

function codeRoutes(svc) {
  const set = new Set();
  const dirs = [join(root, "services", svc, "internal", "adapters", "inbound", "http"), join(root, "services", svc, "cmd", "api")];
  for (const f of dirs.flatMap(goFiles)) {
    for (const m of readFileSync(f, "utf8").matchAll(/"(GET|POST|PUT|PATCH|DELETE) (\/v1\/[^"\s]*)"/g)) {
      set.add(`${m[1]} ${m[2]}`);
    }
  }
  return set;
}

function specRoutes(file) {
  const set = new Set();
  let inPaths = false;
  let path = null;
  for (const raw of readFileSync(file, "utf8").replace(/\r\n/g, "\n").split("\n")) {
    if (/^paths:\s*$/.test(raw)) {
      inPaths = true;
      continue;
    }
    if (inPaths && /^\S/.test(raw)) inPaths = false;
    if (!inPaths) continue;
    const p = raw.match(/^ {2}(\/\S+):\s*$/);
    if (p) {
      path = p[1];
      continue;
    }
    const m = raw.match(/^ {4}([a-z]+):/);
    if (m && path && METHODS.includes(m[1])) set.add(`${m[1].toUpperCase()} ${path}`);
  }
  return set;
}

let failed = false;
const summary = [];
const dir = join(root, "contracts", "openapi");
for (const name of existsSync(dir) ? readdirSync(dir) : []) {
  if (!name.endsWith(".yaml")) continue;
  const svc = name.replace(/\.yaml$/, "");
  const code = codeRoutes(svc);
  const spec = specRoutes(join(dir, name));
  for (const r of code) if (!spec.has(r)) { console.error(`undocumented: ${svc} ${r} (add it to contracts/openapi/${name})`); failed = true; }
  for (const r of spec) if (!code.has(r)) { console.error(`stale: ${svc} ${r} is in contracts/openapi/${name} but not in the code`); failed = true; }
  summary.push(`${svc} ${code.size} routes`);
}

// AsyncAPI: every documented message type is written by some outbox.
const asyncDir = join(root, "contracts", "asyncapi");
for (const name of existsSync(asyncDir) ? readdirSync(asyncDir) : []) {
  if (!name.endsWith(".yaml")) continue;
  const svc = name.replace(/\.yaml$/, "");
  const src = goFiles(join(root, "services", svc, "internal")).map((f) => readFileSync(f, "utf8")).join("\n");
  const types = [...readFileSync(join(asyncDir, name), "utf8").matchAll(/^\s+x-event-type:\s*([a-z0-9_.]+)\s*$/gm)].map((m) => m[1]);
  for (const t of types) {
    if (!src.includes(`"${t}"`) && !src.includes(`'${t}'`)) {
      console.error(`asyncapi: ${svc} documents ${t} but no code writes it`);
      failed = true;
    }
  }
  summary.push(`${svc} ${types.length} events`);
}

if (failed) process.exit(1);
console.log(`contracts in sync: ${summary.join(", ")}`);
