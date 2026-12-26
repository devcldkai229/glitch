#!/usr/bin/env node
/**
 * Compute Nx affected projects for GitHub Actions outputs.
 * Writes: web=true|false, ops=true|false, mobile=true|false, go=["identity",...], py=["glitch-ai","search"] (JSON arrays).
 */
import { execSync } from "node:child_process";
import { appendFileSync } from "node:fs";

const GO_PROJECTS = new Set([
  "identity",
  "community",
  "messaging",
  "notification",
  "realtime",
  "subscription",
  "media",
  "cosmetics",
  "publishing",
  "broadcast",
  "commerce",
  "payment",
  "gateway-auth",
  // Shared Go module (GL-ADR-050); services list it in implicitDependencies.
  "go-platform",
]);

// Python projects (uv workspace, GL-ADR-029). A project missing here is
// silently skipped by CI, like GO_PROJECTS.
const PY_PROJECTS = new Set(["glitch-ai", "search", "interpreter", "voice-memory", "qa", "catchup", "lens", "moderation", "worldseed"]);

function sh(cmd) {
  return execSync(cmd, {
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"],
  }).trim();
}

function parseProjects(raw) {
  if (!raw) return [];
  try {
    const parsed = JSON.parse(raw);
    if (Array.isArray(parsed)) return parsed.map(String);
  } catch {
    // fall through — nx may print newline-separated names
  }
  return raw
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter(Boolean);
}

const event = process.env.GITHUB_EVENT_NAME || "push";
const before = process.env.GITHUB_EVENT_BEFORE || "";
const sha = process.env.GITHUB_SHA || "HEAD";
const baseRef = process.env.GITHUB_BASE_REF || "main";

let projects;

const firstPush = !before || /^0+$/.test(before);

if (event === "pull_request") {
  const base = `origin/${baseRef}`;
  const raw = sh(
    `npx nx show projects --affected --base=${base} --head=HEAD --json`,
  );
  projects = parseProjects(raw);
} else if (firstPush) {
  const raw = sh(`npx nx show projects --json`);
  projects = parseProjects(raw);
} else {
  try {
    const raw = sh(
      `npx nx show projects --affected --base=${before} --head=${sha} --json`,
    );
    projects = parseProjects(raw);
  } catch {
    // Fallback if base commit is unavailable (force-push / shallow history).
    const raw = sh(`npx nx show projects --json`);
    projects = parseProjects(raw);
  }
}

const go = projects.filter((p) => GO_PROJECTS.has(p));
const py = projects.filter((p) => PY_PROJECTS.has(p));
const web = projects.includes("web");
const ops = projects.includes("ops");
const mobile = projects.includes("mobile");

const outFile = process.env.GITHUB_OUTPUT;
const lines = [`web=${web}`, `ops=${ops}`, `mobile=${mobile}`, `go=${JSON.stringify(go)}`, `py=${JSON.stringify(py)}`];

if (outFile) {
  appendFileSync(outFile, `${lines.join("\n")}\n`);
}

console.log(`affected projects: ${JSON.stringify(projects)}`);
console.log(`web=${web}`);
console.log(`ops=${ops}`);
console.log(`mobile=${mobile}`);
console.log(`go=${JSON.stringify(go)}`);
console.log(`py=${JSON.stringify(py)}`);
