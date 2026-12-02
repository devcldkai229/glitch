# GLITCH — Claude Code

@AGENTS.md

## Claude-specific harness (`.claude/`)

Usage guide, safety model and maintenance: [.claude/README.md](.claude/README.md).

**Rules** load automatically when you touch matching paths (Claude Code ≥ 2.1):

| Rule | Paths |
|---|---|
| [go-services](.claude/rules/go-services.md) | `services/**/*.go` |
| [database](.claude/rules/database.md) | migrations, `adapters/outbound/postgres/**` |
| [security-auth](.claude/rules/security-auth.md) | auth code in services, web auth/BFF routes, Traefik config |
| [frontend](.claude/rules/frontend.md) | `apps/web/**` |
| [infrastructure](.claude/rules/infrastructure.md) | `infra/**`, `deploy/**`, `.github/**`, `tools/**` |

**Skills** (`/name` or picked automatically):

| Skill | Use for |
|---|---|
| `/implement-go-api` | New or changed Go endpoint / use case / repository |
| `/database-query-review` | Migration, index, query or transaction review with EXPLAIN plans |
| `/architecture-review` | Ownership, layering and contract check of a diff or design |
| `/frontend-feature` | New or changed `apps/web` screen or component |
| `/test-and-review` | Scoped verification of a change before handoff or PR |
| `/terraform-plan-review` | Read-only Terraform review; never applies |

**Subagents** (read-only reviewers; they report, they do not edit): `architecture-reviewer`, `go-backend-reviewer`, `database-reviewer`, `frontend-reviewer`, `security-reviewer`. Use one when an independent second opinion helps (a PR-sized diff, a migration, an auth change). Do not fan out all five for a small change.

**Enforced guards** (hooks in `.claude/settings.json`): destructive Terraform/AWS/kubectl/Docker-volume/Git/migration commands and secret-file reads are blocked; credential-looking content cannot be written; `gofmt` is checked after each `.go` edit. If a guard blocks something the user asked for, explain why and give them the exact command to run themselves. Never work around a guard.

## Working style for this repo

- Read the code before trusting a doc. Mark statements IMPLEMENTED / PARTIAL / PLANNED when describing the system.
- Reuse what is there: the Cursor skills in `.cursor/skills/` hold deeper GLITCH guidance (Go, database, DevSecOps, distributed systems, Terraform). The Claude skills link to them instead of copying.
- Run the smallest relevant Nx target, not `ci:all`.
- A change that adds a route, worker, event, dependency or money flow follows the [Observability Definition of Done](docs/observability/definition-of-done.md) (logs with ctx, traces, bounded labels, alert + runbook + promtool test), verified with `tools/obs-verify.py`.
- Check `git status` before editing. If the tree is dirty with changes you did not make, leave them alone and ask.
- GLITCH docs and reviews are written in Vietnamese; reply in Vietnamese unless asked otherwise. Keep code, identifiers and commit messages in English.
