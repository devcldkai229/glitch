---
name: test-and-review
description: Verify a GLITCH change before handoff or PR — pick and run the right scoped Nx targets for the touched projects, check for skipped integration tests, review the diff for risk (authz, races, migrations, secrets), and report exactly what was and was not verified. Use when finishing a task, before opening a PR, or when asked "is this ready?".
---

# Test and review a change

## 1. What changed

```bash
git status --short
git diff --stat main...HEAD
git diff --stat                      # uncommitted
pnpm exec nx show projects --affected --base=main --head=HEAD
```

If unrelated uncommitted changes are present (another agent's work), exclude them from the review and say so.

## 2. Run the matching checks

| Touched | Run |
|---|---|
| `services/<svc>/**` | `pnpm exec nx run-many -t lint,vet,test-unit,test-integration,build -p <svc> --parallel=1` (gateway-auth: no `test-integration`) |
| Go concurrency-sensitive code | also `cd services/<svc> && go test -race ./tests/...` (needs CGO + a C compiler; on Windows this often fails to start, so report that instead of "passed") |
| `apps/web/**` | `pnpm exec nx run-many -t lint,typecheck,build -p web --parallel=1` |
| `apps/web/src/lib/**` logic | `cd apps/web && node --test --experimental-strip-types <file>.test.ts` |
| `infra/terraform/**` | `/terraform-plan-review` (static only) |
| `nx.json`, root `package.json`, `ci.yml` | these are shared globals: every project is affected; run `pnpm run affected:ci` only if the user agrees to the runtime |
| `.claude/hooks/**` | `node --test .claude/hooks/hooks.test.mjs` |

Read the output: integration tests print `SKIP ... postgres container unavailable` without Docker. A skipped suite is **not** a pass.

## 3. Risk review of the diff

For each changed file, ask:

- **Authz**: does any new path accept an ID from the client and act on it without checking the principal? Any route added outside `authMW`?
- **Races**: read-modify-write without a `version` guard, lock or unique constraint? Goroutines sharing state?
- **Transactions**: multiple writes not in one transaction; outbox outside the TX; network call inside a TX?
- **Migrations**: edited an existing migration? Model/mapper in sync? Destructive DDL?
- **Contracts**: response shape changed without updating the web types / contract doc?
- **Secrets/logging**: tokens, emails or keys logged; `.env` or state files staged (`git status` must not list them)?
- **Scope**: files outside the task's ownership changed?

For a large or sensitive diff, delegate an independent pass to the matching subagent (`go-backend-reviewer`, `database-reviewer`, `security-reviewer`, `frontend-reviewer`, `architecture-reviewer`).

## 4. Report (always this shape)

```
Verified:   <command> → pass/fail (counts)
Skipped:    <suite> — reason
Not verified: Google sign-in E2E / real mail delivery / Traefik smoke / visual check / -race …
Risks found: P0..P3 with file:line
Ready for PR: yes / no — blocking items
```

Never claim a check passed that was not run.
