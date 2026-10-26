import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import path from "node:path";

const cwd = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const result = spawnSync(
  "go",
  ["test", "./tests/integration/...", "-count=1", "-timeout", "15m"],
  { cwd, encoding: "utf8", shell: process.platform === "win32" },
);
if (result.stdout) process.stdout.write(result.stdout);
if (result.stderr) process.stderr.write(result.stderr);
if (result.error) {
  console.error(result.error);
  process.exit(1);
}
const out = `${result.stdout ?? ""}\n${result.stderr ?? ""}`;
if (/^--- SKIP:/m.test(out)) {
  console.error("community test-integration: failing because one or more tests were SKIPPED (Docker required)");
  process.exit(1);
}
process.exit(result.status ?? 1);
