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

## Done 2026-12-03
- [x] M generation stopped at 7,863 / 237,682 sessions (owner request). Resume with `run-overnight.ps1`.
- [x] Owner chose to REPLACE S with M: S accounts unbound, S unloaded (plus ~1.3k app-created rows that depended on S), M materialized and loaded (1,507,505 rows; 50,001 users, 4,202 communities). Cross-schema leftovers of S in core schemas purged; leftovers in other services (commerce, cosmetics, publishing, broadcast, media) reported, not deleted.
- [x] Fixes: preflight SQL goes on stdin (WinError 206 with 50k handles); thread `reply_count` now counts deleted replies too (Messaging never decrements).
- [x] New commands `validate`, `audit` (docs/schema-mapping.md, schemas/db-schema.json), `report` (generation.json), `golden` (golden.jsonl); unit tests; `project.json`; CI (`worldseed` in PY_PROJECTS).
- [x] `accounts plan --profile M --count 1000`; owner runs `E:\glitch-worldseed\Meportseset-cognito-and-create-m.ps1` (deletes every pool user, creates the 1,000), then `accounts bind --profile M --issuer https://cognito-idp.ap-southeast-1.amazonaws.com/<pool> --confirm`.

## Next (in order)
1. (done for S) `materialize/`: per-owner rows from world + journal (identity, community, messaging incl. seq/threads/replies/mentions `<@uuid>`/revisions/deletes/reactions/pins/attachments/read cursors, notification, subscription incl. payment_methods/attempts/simulator events with plan_version ids `01a1f000-0000-7000-8001-00000000000{1..4}`), programmatic delays + nonlexical inserts, manifest with sha256. Chunk by community to bound memory.
2. (done 2026-12-03) `validate`, `golden`, `report`.
3. (done 2026-12-03) `audit` → `docs/schema-mapping.md` + `schemas/db-schema.json`.
4. `load --local-only --confirm` (asyncpg COPY with each `<svc>_migrate` role from the service `.env`, refuse non-local) / `unload`; then `pnpm search:backfill` per community.
5. (done 2026-12-03: unit tests, project.json, CI) Still open: testcontainers integration with all goose migrations, PR.

## Run state
- Output: `E:\glitch-worldseed\{S,M}\` (`world/`, `plan/`, `gen/journal-*.jsonl`, `gen/failed.jsonl`, `reports/`).
- Runner log: `E:\glitch-worldseed\runner.log`; per-profile `reports/generate.log`.
- Measured: qwen2.5 7B Q4 on RTX 4060 ≈ 52 tok/s; M ≈ 9–10 days of generation.
- Resume generation: `powershell -ExecutionPolicy Bypass -File tools\worldseed\run-overnight.ps1`

## Done 2026-12-11 (scale)
- [x] Composed worlds X1–X3 (`scale build`), M's silent vi/en channels filled (`scale fill` → `M-FILL`), all loaded next to M in local `glitch-postgres`: 200,001 users, 10,802 communities, 70.7K channels, 15.1M messages (4.3M DMs). `validate` ok.
- [x] `extras` (social graph, wallets/payments, broadcasts/gifts, cosmetics, voice, reports, DMs, TEXT Glints); state in `<out>/extras.json`, a step runs once. Ledger rows are append-only, so `unload` cannot remove them.
- [x] `live`: detached generator (Ollama + composer); `<out>/live/{PID,live.log,STOP}`; create `STOP` to end it; stops by itself below 15 GB free on C.
- Text quality: X/M-FILL/DM text is `composer.v1` (grammar), about half of the bodies are unique. Not for pre-training a language model; message-level labels exist for X*/M-FILL (`operational/labels`), not for DMs or live. human review: NOT_RUN.

## Done 2026-12-11 (training data)
- [x] `train write`: local-model rows (moderation with a second judging pass, teacher labels, chat Q&A, summaries, translations) → `<out>/train/raw`; resumable, `<out>/train/STOP` ends it, `write.log` shows progress. It needs about 30-40 h of GPU for the full quotas.
- [x] `train export`: `<out>/train/datasets` with train/val/test, `manifest.json`, `DATASET_CARD.md` (limits written there). Re-run any time; a full writing run refreshes the model-written sets when it ends.
- [x] `live --llm-every 0`: composer only, so the writer has the GPU; live labels now carry message ids.
- Known limits: a 7B model writes weak Vietnamese insults/harassment/threats, so only rows its judge agrees with count, and `moderation_disputed` is the first thing to review by hand. Nothing uploaded; human review: NOT_RUN.

## Done 2026-12-12 (500K people)
- [x] X4..X9 + `extras --round 2`, run by `<out>/pipeline-500k.sh` (log `pipeline-500k.log`, resumable). Database: 500,001 users, 25,022 communities, 32.0M messages, 4.0M memberships, 1.8M friendships, 2.6M follows, 250K Glints, 4.8M Glint reactions; 32 GB; `validate` ok.
- [x] `train export` again: 14.3M interactions, 6.4M distinct labelled messages, 95K retrieval questions, and the recommendation sets (`train_rec.py`).
- `train write` unloads the model when less than 2.5 GB of memory is free: Ollama's cache had grown to about 14 GB and nearly filled the machine. Do not run a world build next to it.
