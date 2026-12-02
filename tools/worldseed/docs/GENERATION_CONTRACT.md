# WorldSeed generation contract — operational, not training

## Precedence and scope
Latest owner target: M = 50,000 users, 4,200 communities, 35,000 channels, 2,400,000 messages. Other targets in configs are proposed. Original 26-Nov seed request is retained verbatim; its smaller M/L counts are superseded by configs. Exact repo migrations, enum checks, domain code and current API plans override all illustrative schema names. No schema migration is authorized by this pack. All data are synthetic; no external accounts, real chats, real secrets, or actual payments. No model training, fine-tuning, training split, or automatic ingestion into production.

## Layers and ownership
- Corpus: topic packs, concepts, voices, multi-turn sessions; these are inspiration and structured generation inputs, not DB rows. Never repeat them at scale just by renaming users.
- World: stable personas, synthetic time arcs, member relationships, fictional facts and revisions, session plans. IDs here map to operational IDs only via a versioned exporter. No age or background column added to Identity.
- Operational: one directory per service/table, compressed UTF-8 JSONL shards (50k–100k rows configurable). Manifest contains actual count, SHA-256, schema hash/commit, generator/corpus version, fixed as_of, seed, configuration digest, shard ordering and status.
- Evaluation: search/RAG/ACL cases tied to committed synthetic facts and actual generated IDs, no train data.
- Assets: rights-checked local generated/original files, manifest, deterministic fallbacks. Never invent S3 keys that cannot resolve if visible in UI. Metadata-only attachments must show honest unavailable states.

## Mandatory audit output
Create `docs/schema-mapping.md` with service, migration, table, column/type/nullable/default, constraints, enum source, foreign/logical refs, seed order, derivation, and unresolved questions. Mark unsupported tables SKIPPED with reasons. Reconcile GRACE, invoice statuses, ACCOUNT_DELETION, settings.ai/rules, actual topic keys, caps, permission evaluator and historical ACL. The old requirement's OPEN/PAST_DUE invoice labels and canceled deletion state are not guaranteed. FREE is rowless if current service follows that plan; distinguish USER and COMMUNITY. No assumed `join_requests`, `conversation_sessions`, or `age` tables.

## Planned CLI surface (not implemented in starter)
`audit`, `plan`, `generate --profile S|M|L --seed ... --as-of ... --output ...`, `validate --dataset ...`, `sample --strata ...`, `export`, `load --local-only --confirm ...`, `report`. Dry run and checkpoint/resume; no load default. Model generation optional and explicitly authorized, with local or approved provider only. Preserve model/version, prompt hash, accepted batch hashes and seeds; model calls are not necessarily deterministic even with a seed, so replay accepted cached batches for reproducibility. Use atomic shard rename and resume manifest. Never claim a dataset is complete before all counts validate.

## Constraints
Temporal membership and effective permission at message time; historical vs current ACL distinguished; roles and overrides interpreted by actual evaluator, not an invented precedence rule. Sequence across root and thread replies, tombstones, no cross-channel references. Active membership counts exact. Hot channels, long tail, entitlement-aware quota, pin/reaction caps, consistent assets/notifications. No impossible negative reserved/consumed or duplicate current subscriptions. Test invalid inputs in quarantined test cases, not canonical data. Separate Unicode normal corpus NFC from intentional NFD/zero-width cases. No private text in discovery/search/RAG; use true app reindex pipeline.

## Quality workflow
Generation in batches with review, rejection, regeneration, and checkpoints. Sample by topic/language/generation/style/size/time and include hot/cold communities. Evaluate naturalness (1–5), context, consistency, sociolinguistic appropriateness, distinctness. Require mean >=4/5 and >=95% acceptable in reviewed sample; report sample size, reviewers, limitations, subgroup scores. No automatic score treated as human review. Detect exact and near-duplicate multi-turn sessions, exempt natural short acknowledgements and deliberate fixtures; no slot-swapping inflation. Reject formulaic AI prose, repetitive alternating patterns, formal conclusions, forced slang, age stereotypes, factual fabricated real news and inconsistent histories. Keep edge cases labeled and separate. Reports should distinguish target, actual, failed, skipped, and not run.
