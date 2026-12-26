#!/usr/bin/env node
// Generates Go code for contracts/proto into every service module that serves
// or calls it (GL-ADR-027). Services are independent modules, so each gets
// its own copy under internal/gen/<pkg>/v1 (committed; CI does not need buf).
//
// Needs the pinned tools on PATH (GOPATH/bin):
//   go install github.com/bufbuild/buf/cmd/buf@v1.47.2
//   go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.34.2
//   go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1
// Python stubs for libs/py/glitch_ai (GL-ADR-029) come from grpcio-tools in
// the uv workspace (`uv sync` first); skipped with a notice when uv is absent.
// Usage: node tools/proto-gen.mjs
import { execFileSync } from "node:child_process";
import { mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(fileURLToPath(new URL(".", import.meta.url)), "..");
const mod = (svc) => `github.com/devcldkai229/glitch/services/${svc}`;

// proto package dir → services that need it (server first).
const TARGETS = {
  community: ["community", "messaging", "realtime", "notification", "subscription"],
  identity: ["identity", "messaging", "realtime", "notification", "subscription", "community"],
};

for (const [proto, services] of Object.entries(TARGETS)) {
  for (const svc of services) {
    const template = {
      version: "v2",
      managed: {
        enabled: true,
        override: [{ file_option: "go_package_prefix", value: `${mod(svc)}/internal/gen` }],
      },
      plugins: [
        { local: "protoc-gen-go", out: `services/${svc}/internal/gen`, opt: ["paths=source_relative"] },
        { local: "protoc-gen-go-grpc", out: `services/${svc}/internal/gen`, opt: ["paths=source_relative"] },
      ],
    };
    execFileSync("buf", ["generate", "contracts/proto", "--path", `contracts/proto/${proto}`, "--template", JSON.stringify(template)], {
      cwd: root,
      stdio: "inherit",
    });
    console.log(`generated ${proto}/v1 → services/${svc}/internal/gen/${proto}/v1`);
  }
}

// --- Python (glitch_ai.gen.<pkg>.v1) -------------------------------------
const pyOut = join(root, "libs/py/glitch_ai/src/glitch_ai/gen");
const protos = Object.keys(TARGETS).map((p) => `${p}/v1/${p === "community" ? "authz" : "users"}.proto`);
let uvOK = true;
try {
  execFileSync("uv", ["--version"], { stdio: "ignore" });
} catch {
  uvOK = false;
  console.log("uv not found: skipped Python stubs (libs/py/glitch_ai/src/glitch_ai/gen)");
}
if (uvOK) {
  // Only the packages generated here: gen/ also holds ops_catalog.py (ops-perms-gen.py).
  for (const p of Object.keys(TARGETS)) rmSync(join(pyOut, p), { recursive: true, force: true });
  mkdirSync(pyOut, { recursive: true });
  execFileSync(
    "uv",
    ["run", "--frozen", "python", "-m", "grpc_tools.protoc", "-I", "contracts/proto",
      `--python_out=${pyOut}`, `--pyi_out=${pyOut}`, `--grpc_python_out=${pyOut}`, ...protos],
    { cwd: root, stdio: "inherit" },
  );
  // protoc emits top-level imports ("from community.v1 import …"); make them
  // package-relative to glitch_ai.gen and add the package markers.
  const walk = (dir) => {
    writeFileSync(join(dir, "__init__.py"), "");
    for (const e of readdirSync(dir, { withFileTypes: true })) {
      const p = join(dir, e.name);
      if (e.isDirectory()) walk(p);
      else if (e.name.endsWith(".py") || e.name.endsWith(".pyi")) {
        const src = readFileSync(p, "utf8").replace(/^from ((?:community|identity)\.v1) import /gm, "from glitch_ai.gen.$1 import ");
        writeFileSync(p, src);
      }
    }
  };
  walk(pyOut);
  console.log(`generated Python stubs → libs/py/glitch_ai/src/glitch_ai/gen`);
}
