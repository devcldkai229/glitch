# GLITCH Claude Code harness

How the files under `.claude/` fit together, what they enforce, and how to maintain them. Entry point for the model is the root [CLAUDE.md](../CLAUDE.md), which imports [AGENTS.md](../AGENTS.md).

Requires Claude Code **2.1 or newer** for path-scoped rules (`.claude/rules/` with `paths:`). The VS Code extension in use is 2.1.x; the npm CLI found on this machine was 2.0.28 and would ignore the rules folder. Update it with `npm i -g @anthropic-ai/claude-code`.

## Layout

```text
CLAUDE.md                  Claude entry: imports AGENTS.md, lists rules/skills/agents
AGENTS.md                  Agent-neutral rules (also read by Codex; Cursor keeps .cursor/rules)
.claude/
  settings.json            Shared permissions + hooks (committed)
  settings.local.json      Your machine-only overrides (gitignored, optional)
  CLAUDE.local.example.md  Template for a personal CLAUDE.local.md (gitignored)
  rules/                   Path-scoped conventions, loaded when matching files are touched
  skills/<name>/SKILL.md   Workflows: /implement-go-api, /database-query-review, /architecture-review,
                           /frontend-feature, /test-and-review, /terraform-plan-review
  agents/*.md              Read-only reviewer subagents
  hooks/*.mjs              Guard scripts (Node, no deps) + hooks.test.mjs
docs/architecture/current-repository-map.md   What exists (status per component)
docs/architecture/architecture-drift.md       Where docs and code disagree
docs/development/agent-workflow.md            Parallel agents, worktrees, handoff
```

Nothing in `.cursor/` was changed. Claude skills link to the Cursor skills for depth (Go, database, DevSecOps, distributed systems, Terraform) instead of copying them, so each topic has one maintained source.

## Using it

| Situation | Do |
|---|---|
| New/changed Go endpoint | `/implement-go-api`, then `/test-and-review` |
| Migration, index, slow query | `/database-query-review` or ask for the `database-reviewer` subagent |
| Cross-service or contract change | `/architecture-review` or the `architecture-reviewer` subagent |
| UI screen | `/frontend-feature`; Cursor-built UI can be checked by `frontend-reviewer` |
| Auth, tokens, uploads, routing | the `security-reviewer` subagent |
| Terraform | `/terraform-plan-review` (never applies) |
| Before a PR | `/test-and-review`, then the handoff block from `agent-workflow.md` |

Subagents are read-only (`Read, Grep, Glob, Bash`; no Edit/Write) and return a fixed report shape. Invoke them explicitly ("use the database-reviewer on this migration"); one or two per change is plenty.

## Safety model

Instructions in markdown are guidance; these are the enforced layers:

1. **Permissions** (`settings.json`)
   - `deny`: reading `.env*` secrets, `*.tfstate*`, `terraform.tfvars`, keys, `.terraform/`; the main destructive Terraform/Git commands.
   - `ask`: `terraform init/plan/output`, any `aws`/`awslocal`, `git push/merge/rebase/worktree`, `docker compose up/down`, migrations, `gh pr create`.
   - `allow`: read-only Git, scoped Nx targets, `go vet`, unit tests, `gofmt -l`, `terraform fmt -check/validate`, `node --test`.
   - `disableBypassPermissionsMode` prevents `--dangerously-skip-permissions` in this project.
2. **`hooks/guard-shell.mjs`** (PreToolUse, Bash + PowerShell) blocks with exit 2:
   - Terraform `apply/destroy/import/state */refresh/force-unlock/taint`, `-auto-approve`, `init -migrate-state`, `tf-dev.ps1 apply`.
   - AWS CLI calls outside get/list/describe/…, **LocalStack included**.
   - `kubectl`/`helm` mutations, Docker volume deletion, `compose down -v`, `system prune`.
   - Force-push, `reset --hard`, `clean -f`, `checkout --`/`.`, `restore` without `--staged`, `stash drop/clear`, `branch -D`, `worktree remove --force`, history rewrites, `--no-verify`, `gh pr merge`/release/workflow/secret.
   - `migrate down/reset/redo`, goose down, `psql` DROP/TRUNCATE/unbounded DELETE, `dropdb`.
   - Recursive delete of the repo root or top-level directories, deletion of `*.tfstate` or `~/.glitch/tfstate`.
   - Reading secret files through the shell.
3. **`hooks/guard-secrets.mjs`** (PreToolUse, Write/Edit/MultiEdit) blocks content that looks like an AWS key, private key, Google OAuth secret (`GOCSPX-`), GitHub/Slack token or literal JWT, and blocks writing `*.tfstate`.
4. **`hooks/check-gofmt.mjs`** (PostToolUse) reports an unformatted `.go` file right after an edit. It never rewrites the file.

When a guard blocks something the user really wants, Claude explains and hands over the exact command; the user runs it in their own terminal. Do not loosen a guard for one task. Change it in a reviewed commit with a test.

Limits:
- The guards match command text. Indirection (a script that runs `terraform apply`, an alias, an encoded command) can get past them. They cut down on accidents; they do not contain a hostile actor.
- Integration tests with testcontainers and the Nx targets are allowed and run locally only.

Runtime requirements: Node ≥ 18 on PATH (the repo uses Node 22). On Windows, Claude Code runs hook commands through Git Bash, which expands `$CLAUDE_PROJECT_DIR`. `gofmt` is optional; the check is skipped without it.

## Personal settings

- `CLAUDE.local.md` at the repo root: copy `.claude/CLAUDE.local.example.md`. Gitignored.
- `.claude/settings.local.json`: extra allow rules for your machine (for example your AWS profile name for read-only calls). Gitignored. Never put credentials in either file.

## Maintaining the harness

- Test the hooks after editing: `node --test .claude/hooks/hooks.test.mjs`. Add a case for every new rule (both a block and an allow).
- Check settings JSON: `node -e "JSON.parse(require('fs').readFileSync('.claude/settings.json','utf8'))"`.
- When a service, route family, migration or infra root lands, update `docs/architecture/current-repository-map.md`. When a drift row is resolved, delete it from `architecture-drift.md`.
- Keep `CLAUDE.md` + `AGENTS.md` under ~200 lines together. Detail goes in rules (path-scoped) or skills (on demand).
- A new rule must not restate another file. Link to it.
