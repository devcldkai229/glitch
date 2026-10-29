/**
 * Tests for the GLITCH Claude Code hooks.
 * Run: node --test .claude/hooks/hooks.test.mjs
 */
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { dirname, join } from "node:path";
import { describe, it } from "node:test";
import { fileURLToPath } from "node:url";

import { evaluate as evaluateShell } from "./guard-shell.mjs";
import { evaluate as evaluateWrite } from "./guard-secrets.mjs";

const here = dirname(fileURLToPath(import.meta.url));

function runHook(script, payload) {
  return spawnSync(process.execPath, [join(here, script)], {
    input: typeof payload === "string" ? payload : JSON.stringify(payload),
    encoding: "utf8",
  });
}

describe("guard-shell blocks", () => {
  const blocked = [
    "terraform apply",
    "terraform apply tfplan",
    "terraform -chdir=infra/terraform/live/local apply",
    "cd infra/terraform/live/dev && terraform destroy",
    "terraform import aws_cognito_user_pool.this x",
    "terraform state rm module.cognito",
    "terraform state pull",
    "terraform refresh",
    "terraform init -migrate-state",
    "terraform plan -out p && terraform apply -auto-approve p",
    "tofu apply",
    "..\\..\\scripts\\tf-dev.ps1 -Profile glitch-dev -ExpectedAccountId 123456789012 apply tfplan",
    "aws cognito-idp admin-create-user --user-pool-id x --username y",
    "aws --profile glitch-dev --region ap-southeast-1 cognito-idp delete-user-pool --user-pool-id x",
    "aws s3 rm s3://glitch-local-assets --recursive",
    "aws --endpoint-url http://localhost:4566 s3 rb s3://glitch-local-assets",
    "awslocal sqs purge-queue --queue-url x",
    "aws sns publish --topic-arn x --message hi",
    'powershell -Command "aws s3 cp a s3://b"',
    "kubectl apply -f deploy.yaml",
    "kubectl -n glitch delete pod x",
    "helm upgrade --install glitch ./chart",
    "docker volume rm glitch_postgres_data",
    "docker volume prune -f",
    "docker system prune -a",
    "docker compose down -v",
    "cd deploy/docker && docker compose down --volumes",
    "git push --force origin main",
    "git push -f",
    "git push --force-with-lease",
    "git push origin +main",
    "git reset --hard HEAD~1",
    "git clean -fd",
    "git checkout -- apps/web/src/app/page.tsx",
    "git checkout .",
    "git restore apps/web/src/app/page.tsx",
    "git restore --staged --worktree x",
    "git stash drop",
    "git branch -D feature/x",
    "git worktree remove --force ../glitch-wt",
    "git commit -m x --no-verify",
    "gh pr merge 12 --squash",
    "go run ./cmd/migrate down",
    "cd services/identity && go run ./cmd/migrate reset",
    "./bin/migrate down",
    'psql -c "DROP SCHEMA identity CASCADE"',
    'docker exec glitch-postgres psql -U glitch -c "TRUNCATE identity.user_profiles"',
    'psql -c "DELETE FROM identity.user_profiles"',
    "dropdb glitch",
    "rm -rf .",
    "rm -rf ./",
    "rm -rf services",
    "rm -rf /",
    "Remove-Item -Recurse -Force infra",
    "rm infra/terraform/live/local/terraform.tfstate",
    "Remove-Item $env:USERPROFILE\\.glitch\\tfstate\\dev -Recurse",
    "cat services/identity/.env",
    "Get-Content deploy/docker/.env",
    "type apps\\web\\.env.local",
    "cat infra/terraform/live/dev/terraform.tfvars",
    "grep -i secret infra/terraform/live/dev/terraform.tfstate",
    "git add .env",
    "cat deploy/docker/.env.cognito-dev",
  ];
  for (const cmd of blocked) {
    it(cmd, () => assert.ok(evaluateShell(cmd), `expected block: ${cmd}`));
  }
});

describe("guard-shell allows", () => {
  const allowed = [
    "terraform fmt -check -recursive",
    "terraform validate",
    "terraform init -backend=false",
    "terraform plan",
    "terraform state list",
    "aws --version",
    "aws sts get-caller-identity --profile glitch-dev",
    "aws --endpoint-url http://localhost:4566 s3 ls",
    "aws sqs list-queues",
    "aws cognito-idp describe-user-pool --user-pool-id x",
    "grep -rn aws services",
    "kubectl get pods -n glitch",
    "helm template ./chart",
    "docker compose up -d",
    "docker compose down",
    "docker compose ps",
    "git status --short",
    "git diff main...HEAD",
    "git log --oneline -20 --grep restore",
    "git push -u origin feature/x",
    "git checkout -b feature/x",
    "git restore --staged apps/web/src/app/page.tsx",
    "git worktree add ../glitch-wt -b feature/x",
    "git branch -d merged-branch",
    "go run ./cmd/migrate up",
    "go run ./cmd/migrate status",
    "go test ./tests/unit/...",
    "pnpm exec nx run identity:test-unit",
    "pnpm services:migrate",
    "rm -rf node_modules",
    "rm -rf apps/web/.next",
    "Remove-Item -Recurse -Force .\\apps\\web\\.next",
    "cat apps/web/.env.example",
    "cat infra/terraform/live/dev/terraform.tfvars.example",
    "cp .env.example .env",
    "git check-ignore -v services/identity/.env",
    "ls services/identity/.env",
    'psql -c "SELECT count(*) FROM identity.user_profiles"',
    'psql -c "DELETE FROM identity.user_blocks WHERE id = $1"',
    "",
  ];
  for (const cmd of allowed) {
    it(cmd || "(empty)", () => assert.equal(evaluateShell(cmd), null, `expected allow: ${cmd}`));
  }
});

describe("guard-secrets", () => {
  // Samples are assembled at runtime so this file itself passes the guard.
  const awsKey = "AKIA" + "ABCDEFGHIJKLMNOP";
  const pem = "-----BEGIN " + "RSA PRIVATE KEY-----";
  const google = "GOCSPX-" + "abcdefghijklmnopqrstuvwx";
  const jwt = "eyJ" + "hbGciOiJSUzI1NiJ9.eyJ" + "zdWIiOiJ1c2VyIn0.c2lnbmF0dXJlLXZhbHVl";

  it("blocks credential-like content", () => {
    for (const s of [awsKey, pem, google, jwt]) {
      assert.ok(evaluateWrite({ file_path: "x.go", content: `v := "${s}"` }), s);
    }
  });
  it("blocks credential in Edit new_string and MultiEdit edits", () => {
    assert.ok(evaluateWrite({ file_path: "a.md", new_string: awsKey }));
    assert.ok(evaluateWrite({ file_path: "a.md", edits: [{ new_string: "ok" }, { new_string: pem }] }));
  });
  it("blocks writing Terraform state", () => {
    assert.ok(evaluateWrite({ file_path: "infra/terraform/live/local/terraform.tfstate", content: "{}" }));
  });
  it("allows placeholders and LocalStack dummy keys", () => {
    assert.equal(
      evaluateWrite({
        file_path: "services/identity/.env.example",
        content: "COGNITO_CLIENT_ID=<app-client-id>\nS3_ACCESS_KEY_ID=test\nS3_SECRET_ACCESS_KEY=test\n",
      }),
      null,
    );
  });
});

describe("hook processes", () => {
  it("guard-shell exits 2 with reason on block", () => {
    const r = runHook("guard-shell.mjs", { tool_name: "Bash", tool_input: { command: "terraform apply" } });
    assert.equal(r.status, 2);
    assert.match(r.stderr, /GLITCH guard blocked/);
  });
  it("guard-shell exits 0 on allow and on malformed input", () => {
    assert.equal(runHook("guard-shell.mjs", { tool_input: { command: "git status" } }).status, 0);
    assert.equal(runHook("guard-shell.mjs", "not json").status, 0);
  });
  it("guard-secrets exits 2 on credential", () => {
    const r = runHook("guard-secrets.mjs", {
      tool_name: "Write",
      tool_input: { file_path: "x.txt", content: "AKIA" + "ABCDEFGHIJKLMNOP" },
    });
    assert.equal(r.status, 2);
  });
  it("check-gofmt ignores non-Go files", () => {
    assert.equal(runHook("check-gofmt.mjs", { tool_input: { file_path: "README.md" } }).status, 0);
  });
});
