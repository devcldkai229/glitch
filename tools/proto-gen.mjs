#!/usr/bin/env node
// Generates Go code for contracts/proto into every service module that serves
// or calls it (GL-ADR-027). Services are independent modules, so each gets
// its own copy under internal/gen/<pkg>/v1 (committed; CI does not need buf).
//
// Needs the pinned tools on PATH (GOPATH/bin):
//   go install github.com/bufbuild/buf/cmd/buf@v1.47.2
//   go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.34.2
//   go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1
// Usage: node tools/proto-gen.mjs
import { execFileSync } from "node:child_process";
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
