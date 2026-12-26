---
name: database-query-review
description: Review GLITCH PostgreSQL work — goose migrations, indexes, GORM/pgx repository queries, transactions, locking, idempotency and N+1 — against the real schema, and prepare safe EXPLAIN (ANALYZE, BUFFERS) scripts. Use for any change under services/*/migrations or adapters/outbound/postgres, or when someone asks whether a query or index is right.
---

# Database query and migration review

Rules: `.claude/rules/database.md`. Deep reference (severity rubric, testing matrix, index myths): `.cursor/skills/glitch-database-design/SKILL.md`. Candidate entity catalogue (not deployed truth): `docs/GLITCH_03_*/` and `docs/database/design-review.md` (DR-xx corrections, AP aliases).

Default mode is **read-only**. Never run DDL/DML against a shared database; EXPLAIN scripts run inside a transaction that rolls back, on local or test data only, and only when the user agrees.

## 1. Build the real picture

1. List the owning schema's migrations in order and read the ones defining the tables involved. The latest migration wins; later files may add indexes or constraints.
2. Read the repository code that issues the query (`adapters/outbound/postgres/*_repo.go`). Write down each SQL statement as PostgreSQL will see it, including GORM-generated ones (`Where`, `Select`, `Order`, `Limit`, `First` adds `ORDER BY pk LIMIT 1`).
3. Read the use case to learn call frequency and whether calls happen in a loop.

## 2. Check, in this order

| Area | Questions |
|---|---|
| Ownership | Only the owning schema touched? No cross-schema FK/JOIN? |
| Correctness | Invariant enforced by a constraint (UNIQUE, CHECK, FK), not just by Go code? Partial unique predicates match the business rule (e.g. `uq_account_deletion_open_user`)? |
| Transactions | One handle per atomic op? Outbox in the same TX? No network call inside? `RowsAffected` checked on guarded updates? |
| Concurrency | What happens with two concurrent callers? Need `version` guard, `FOR UPDATE`, `ON CONFLICT`, or a unique constraint plus retry? Lock order consistent? |
| Idempotency | Retry with the same key → same result; same key with different payload → conflict? |
| N+1 | Any query inside a loop over rows? Use `IN ?` batch loads. |
| Pagination | Keyset on a unique order `(created_at DESC, id DESC)`, cursor bound, `limit` capped? |
| Indexes | For each WHERE/ORDER BY: which existing index serves it? Is a new one redundant with a UNIQUE? Partial predicate constant and present in the query? Write cost on hot tables? |
| Migration safety | Forward-only? Editing an applied file? Locks on large tables (`ALTER … SET NOT NULL`, index without `CONCURRENTLY`)? `NO TRANSACTION` needed? Model/mapper updated? |
| Security | Values parameterized; identifiers from an allowlist; tenant/actor filter present? |

## 3. Evidence for performance claims

Copy [explain-template.sql](explain-template.sql), fill in the query with realistic parameters, and give it to the user (or run it locally with their agreement against the Compose database, `localhost:${POSTGRES_PORT:-5434}`). Compare plans before and after an index. Small dev tables often choose Seq Scan correctly; say so rather than claiming the index is unused. Without a plan, label every performance statement a hypothesis.

## 4. Output

Findings ranked P0 (data loss, cross-tenant leak, ACK before commit) → P3 (naming), each as:

`severity | file:line or SQL | concrete failure scenario | minimal fix | regression test`

Then: what was checked, what was not (no plan run, no concurrency test), and the exact commands for the user to gather missing evidence. Do not edit code unless asked.
