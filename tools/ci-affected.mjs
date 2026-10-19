#!/usr/bin/env node
/**
 * Compute Nx affected projects for GitHub Actions outputs.
 * Writes: web=true|false, go=["identity",...] (JSON array).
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
  "gateway-auth",
]);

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
const web = projects.includes("web");

const outFile = process.env.GITHUB_OUTPUT;
const lines = [`web=${web}`, `go=${JSON.stringify(go)}`];

if (outFile) {
  appendFileSync(outFile, `${lines.join("\n")}\n`);
}

console.log(`affected projects: ${JSON.stringify(projects)}`);
console.log(`web=${web}`);
console.log(`go=${JSON.stringify(go)}`);
