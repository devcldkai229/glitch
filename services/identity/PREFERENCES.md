# Preferences & consent (Identity-owned)

`identity.user_preferences` is the source of truth for DM/mentions/discovery,
behavior tracking, AI features, model training, safety filter, and notification
digest settings.

## Local guarantees

- Opt-in defaults for tracking/AI/training are **false** (default-deny).
- Topic interest selection never flips consent flags.
- Consent-relevant PATCH stamps `privacy_policy_version` from server config
  (`PRIVACY_POLICY_VERSION`) and writes `identity.user.consent_changed` to the
  outbox in the same transaction.
- Optimistic concurrency: PATCH requires `version`; stale updates return 409.

## Downstream (deferred)

Discovery personalization, behavioral ingestion, AI/model pipelines, and
notification delivery must re-read preferences (or consume the outbox) before
acting. If authoritative preferences are unavailable, prefer default-deny.
