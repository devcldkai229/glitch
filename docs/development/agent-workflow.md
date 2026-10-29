# GLITCH — Parallel Agent Workflow

> For anyone running Claude Code, Cursor or Codex on GLITCH at the same time. Short on purpose: one branch per task, one owner per file, a handoff note at the end.

## 1. Before starting a task

```bash
git status --short          # dirty? those changes belong to someone; do not touch them
git branch --show-current
git worktree list           # which other sessions are active, on which branch
git fetch origin && git log --oneline -5 origin/main
```

- If the tree has uncommitted changes you did not make, **stop and ask**. Do not stash, reset, checkout over or commit them.
- Small fix in the current branch's scope → stay. Anything substantial or in another area → a new branch in its own worktree.

## 2. Branches and worktrees

Branch names follow the existing history: `feature/<what>`, `fix/<what>`, `chore/<what>`; agent-specific lanes may use a prefix (`codex/...` already exists).

```bash
# from the main checkout, after checking git status
git worktree add ../glitch-<short-task> -b feature/<task> origin/main
cd ../glitch-<short-task> && pnpm install
```

Rules:
- One session per worktree. Two agents never share a working tree.
- Base new work on `origin/main` unless the task depends on an open branch; then say so in the handoff.
- Worktrees share `.git` but not `node_modules`, `.next`, `bin/` or `.env` files. Copy `.env` files yourself (the agent cannot read them); ports 3000 and 8080–8086 are shared, so only one worktree runs `pnpm dev` / `pnpm services:run` at a time.
- Remove a worktree only after its branch is pushed or merged: `git worktree remove ../glitch-<task>` (never `--force` over uncommitted work).
- Agents do not merge, rebase shared branches or force-push. The human merges PRs.

## 3. File ownership while working in parallel

Agree on lanes per task. Default split:

| Lane | Typically | Owns |
|---|---|---|
| Frontend | Cursor | `apps/web/**` |
| Backend | Claude | `services/<svc>/**` for the service in the task |
| Infra | whoever the human assigns; one at a time | `infra/**`, `deploy/**`, `.github/**`, `tools/**` |

Shared files: only one lane edits them per task, named in the task description. These are `contracts/**`, `docs/architecture/*.md`, root `package.json`, `nx.json`, `pnpm-lock.yaml`, `apps/web/src/lib/api/identity-types.ts`, `deploy/gateway/dynamic/routes.yml` and `.github/workflows/ci.yml`. The other lane reads them and asks for changes in its handoff.

API changes go contract-first: the backend lane updates the contract (or the service's `*.md` notes) and the Go DTO; the frontend lane then updates `identity-types.ts` and the client. Do not both edit the same type file.

## 4. Commits and PRs

- Commit only files in your lane, staged by path (`git add <paths>`, not `git add -A`). Check `git status` shows no `.env`, `*.tfstate`, `terraform.tfvars`, `bin/` or `tsconfig.tsbuildinfo`.
- One concern per PR against `main`; reference FR/NFR IDs when behavior changes (README "Contributing").
- CI runs only affected projects. A PR that changes `nx.json`, root `package.json` or `ci.yml` runs everything.

## 5. Handoff checklist

Paste this in the PR description or hand it to the next session:

```markdown
### Handoff
- Branch / worktree: feature/… at ../glitch-…  (base: origin/main @ <sha>)
- Lane: backend | frontend | infra
- Files changed: <paths, grouped by project>
- Public API / contract changes: <route, method, request/response diff, contract file updated?>
- Events / outbox: <new event types or payload changes, or none>
- Migrations: <services/<svc>/migrations/NNNNN_….sql, or none>; applied locally? yes/no
- Env vars: <new keys added to *.example, or none>
- Tests run: <exact commands → result>; skipped: <suite + reason>
- Not verified: <Cognito E2E, LocalStack, Traefik smoke, visual check, -race, …>
- Unresolved issues / decisions for the owner: <…>
- Merge notes: <depends on PR #…, order, conflicts expected in …>
- Docs: current-repository-map.md / architecture-drift.md updated? yes/no
```
