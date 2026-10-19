# Incident Response & Secrets — GLITCH

## Suspected credential leak

1. Contain safely: identify exposed credential/token, its owner, access and lifetime; avoid copying secret into issue/chat/log.
2. Revoke/rotate credential via approved process and remove attacker access **before** debating Git history cleanup. Record timestamp, scope and who approved.
3. Inspect auth events, CI logs, artifacts, image layers, Terraform state/backups and relevant audit trails for propagation. Cleanup on public logs is not equivalent to revocation.
4. Minimize reproduction; verify rotated secret works, old credential does not. Retain redacted evidence and notify owners per incident severity/privacy policy.
5. Add preventive gate: secret scanner, OIDC/short-lived auth, restricted artifact/log policies; publish blameless postmortem without raw secrets.

## Incident flow

Detection → triage/SEV classification → incident commander + communication owner → preserve evidence → stop blast radius (revoke, isolate, route traffic) → recover from trusted artifact/backup → reconcile authoritative data and outbox/DLQ → validate ACL/data integrity → postmortem with follow-up owner/date and test.

Avoid irreversible rollback suggestions: a Docker/Helm rollback cannot revert DB schemas, a secret rotation may invalidate running workers, and network blocks can interrupt healthy services. State user impact, scope, rollback path, RTO/RPO and approval.

## Operational signals

Monitor 401/403 anomalies, failed authorization decisions (without recording sensitive claims), secret access anomaly, WAF rate limits, unsafe egress, image admission failures, unusual GitHub Actions assumptions, Terraform drift, API p99/5xx, DB backup health, search reindex lag, queue DLQ age, WebSocket disconnect storms, OME bandwidth spikes. Logs must be structured and redacted; traceparent/correlation IDs are okay if not personally identifying.

## Postmortem questions

What was the attacker/fault capability? Which trust boundary failed? What signal detected it? Which failed-open behavior expanded exposure? Why did scanners/tests miss it? How long did exposure persist? Which control/testing/runbook prevents recurrence? What is verified vs hypothesized? How do users/regulators need to be notified based on actual obligations?
