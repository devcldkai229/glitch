# GLITCH Threat Modeling — Assets and Abuse Cases

Work from actual actor/capability and entry point; apply STRIDE selectively, not mechanically. Put one threat per trust crossing, identify owning enforcement layer and produce negative acceptance test.

| Journey | Attacker opportunity | Required boundary / test |
|---|---|---|
| OIDC login/refresh | JWT spoof, audience mixup, stale disabled account, token replay | JWT signature/issuer/audience/type, secure refresh, logout/revocation tests |
| Community join/role change | role self-escalation, invite replay/exhaustion, race for last slot | Community authoritative policy, compare-and-set/invariant, dual-tenant tests |
| Private channel send/read | guessed channel ID, role revoked while subscribed, cache stale | per-resource ACL every command/read/WS subscribe, policy expiry, fail-closed critical path |
| Message edit/delete | IDOR, cross-user edit, mixed versions, hidden content in replies | owner/moderator checks, optimistic concurrency, tombstones and privacy tests |
| Search/RAG | stale index leak, changed ACL, retrieval prompt injection | reauthorize each retrieved document at response/citation, tool scopes, audit and redaction |
| Attachments | disguised malware, size bomb, path/object leak, unauthorized signed URL | size/MIME/AV/quarantine/object-scope and egress tests |
| Subscriptions/billing simulation | over-quota concurrent writes, forged premium flag | authoritative reservation/entitlement version, no billing source of truth in client |
| Recommendation/analytics | consent mismatch, inferred sensitive traits, opt-out ignored | consent-purpose version check, identity minimization, data purge lineage |
| WebSocket/presence | origin bypass, subscription guessing, slow reader, reconnect DDoS | origin/auth/ACL, bounded queues, rate limits, backfill, PII-free logging |
| Media publishing | stolen publish token, unauthorized playback, expensive egress | scoped expiring grants, watermark/revocation, bandwidth limit, private credentials |
| GitHub CI | malicious dependency/action, PR workflow injection, token theft | job permission minimization, SHA pins, no prod credentials for untrusted PR |
| AWS/EKS | wildcard role trust, public DB, pod role escalation, exposed metadata | constrained IAM/OIDC/Pod Identity, private SGs, K8s RBAC/network policies |
| Terraform state | state leak, lock bypass, accidental replacement | S3 IAM/KMS/versioning/lockfile, isolation, reviewed saved plan, recovery drill |

Minimum negative tests: anonymous denied; member of tenant A denied tenant B; revoked user denied after refresh/subscription; invalid audience rejected; malformed payload bounded; duplicate idempotency safe; wrong owner forbidden; RAG uses removed source only as denied/no-answer; stale private object cannot be read.

Classify data (public/internal/confidential/restricted), intended retention, encryption transit/at-rest, processing purpose, consumers, deletion propagation and backup expiry. Do not imply all logs may contain raw message content.
