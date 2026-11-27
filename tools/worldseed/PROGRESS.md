# WorldSeed — progress & handoff (read this first when a session resumes)

Plan: `C:\Users\User\.claude\plans\tender-dreaming-bear.md` (approved 2026-11-26). Branch `feat/worldseed` (stacked on `feat/ai-search`, PR #13).
Owner rules: **free only** (local Ollama, never a paid API), M first then XL, no human review loop (report `human review: NOT_RUN`),
seed must include notification, plan/subscription, invoices, simulated card payments. Never load into anything but local `glitch-postgres`.

## Done
- [x] Starter pack moved to `tools/worldseed/`; package `worldseed` in the uv workspace (`uv run --no-sync worldseed …`).
- [x] Schema audited live from the migrated local DB (tables, CHECKs, FKs, partial uniques, plan catalog with fixed IDs `01a1f000-…`, prices in USD minor units). `docs/schema-mapping.md` NOT written yet.
- [x] `world.py` deterministic allocator (S 3 s, M 25 s): users, communities (49/49 topics), roles, categories, channels, overrides, memberships over time, stress caps (500 channels, 250 roles, 100 overrides), budgets (3 hot ≥50k), facts.
- [x] `perm.py` port of Community `role.EvaluateEffective`.
- [x] `sessions.py` planner (speakers eligible at session time). M frozen: 237,682 sessions / 2,334,737 turns.
- [x] `generate.py` (Ollama, chunks ≤12 lines, validator, MinHash dedup, **fsync journal per session**, failed.jsonl, resume, hard local-only guard).
- [x] `run-overnight.ps1` unattended runner (starts Ollama, S then M, loops until done).

**Do not change `world.py` / `sessions.py` logic that alters IDs or assignments while M generation runs** — generated sessions are keyed by `channel_id:k`. Put fixes in the materializer instead.

## Done 2026-11-27
- [x] S generation complete (4,016 sessions). `materialize.py` + `load.py` (docker exec psql COPY, allowlisted local containers, preflight, unload by manifest) + `accounts.py` (demo Cognito logins: plan -> owner-run ps1 -> bind/unbind).
- [x] Verified in throwaway `worldseed-verify-pg` (all 5 services migrated): load OK, 11 integrity queries = 0 violations.
- [x] **S loaded into local glitch-postgres** (75,861 rows; 500 users, 40 communities, 23,832 messages). Undo: `worldseed unload --profile S --confirm`.
- Demo accounts planned (20) in `E:/glitch-worldseed/S/reports/`; owner must run `create-demo-accounts.ps1` (real AWS), then `accounts bind`.

## Next (in order)
1. (done for S) `materialize/`: per-owner rows from world + journal (identity, community, messaging incl. seq/threads/replies/mentions `<@uuid>`/revisions/deletes/reactions/pins/attachments/read cursors, notification, subscription incl. payment_methods/attempts/simulator events with plan_version ids `01a1f000-0000-7000-8001-00000000000{1..4}`), programmatic delays + nonlexical inserts, manifest with sha256. Chunk by community to bound memory.
2. `validate` (constraints from the live schema, orphans, uniqueness, temporal ACL with `perm.evaluate`, counters), `golden` (facts → questions), `report` (style/intent/length histograms, `human review: NOT_RUN`).
3. `audit` → `docs/schema-mapping.md` (+ `schema.json`).
4. `load --local-only --confirm` (asyncpg COPY with each `<svc>_migrate` role from the service `.env`, refuse non-local) / `unload`; then `pnpm search:backfill` per community.
5. Tests (pytest unit + testcontainers integration with all goose migrations), project.json, CI, docs, PR.

## Run state
- Output: `E:\glitch-worldseed\{S,M}\` (`world/`, `plan/`, `gen/journal-*.jsonl`, `gen/failed.jsonl`, `reports/`).
- Runner log: `E:\glitch-worldseed\runner.log`; per-profile `reports/generate.log`.
- Measured: qwen2.5 7B Q4 on RTX 4060 ≈ 52 tok/s; M ≈ 9–10 days of generation.
- Resume generation: `powershell -ExecutionPolicy Bypass -File tools\worldseed\run-overnight.ps1`
