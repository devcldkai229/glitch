# Alert Catalog (GL-ADR-061)

Nguồn sự thật là các rule trong `deploy/docker/observability/rules/*.yml` (Prometheus) và `loki-rules/fake/*.yml` (Loki, cảnh báo dựa trên dòng log); bảng ở §4 được sinh từ chính các file đó. `tools/obs-verify.py` kiểm hai điều: mọi alert trong rule đều có mặt ở đây, và mọi alert đều đủ contract.

## 1. Contract của một alert

| Phần | Trường | Ý nghĩa |
|---|---|---|
| Nhãn | `priority` | P0–P3 (§2) |
| | `severity` | `critical` (P0), `high` (P1), `warning` (P2), `info` (P3) |
| | `channel` | `payment`, `security`, `infrastructure`, `services` hoặc `media`, tức kênh Slack của domain |
| | `owner` | Team chịu trách nhiệm. Alert chung lấy owner từ registry `glitch:service_owner` |
| | `service` | Deployable hoặc thành phần |
| | `env` | Gắn tự động từ `external_labels` của Prometheus (`local`) |
| Annotation | `summary` | Điều kiện quan sát được, có giá trị hiện tại |
| | `impact` | Ảnh hưởng tới người dùng, viết bằng ngôn ngữ của người dùng |
| | `dashboard` | Link Grafana |
| | `logs` | Truy vấn LogQL (hoặc lệnh `docker logs` cho container hạ tầng) |
| | `traces` | Link tìm kiếm Jaeger |
| | `runbook` | `docs/observability/runbooks.md#<anchor>` |

## 2. Priority

| Priority | Nghĩa | Ví dụ | Tới đâu | Lặp lại khi còn firing |
|---|---|---|---|---|
| **P0** | Toàn hệ thống hỏng, hoặc tiền sai | `LedgerImbalance`, `PostgresDown` | `#alert-critical` + kênh domain | 15 phút |
| **P1** | Một hành trình chính hỏng, hoặc có người bị nợ tiền | `PaymentRefundFailed`, `ServiceDown` (tier 1), `LiveKitDown` | `#alert-critical` + kênh domain | 1 giờ |
| **P2** | Suy giảm; cần xử lý trong ngày | `OutboxLagging`, `CircuitOpen` | kênh domain | 4 giờ |
| **P3** | Xu hướng, thông tin | `RedisEvictions`, `LoginSlow` | kênh domain (gom 5 phút) | 12 giờ |

**Escalation** hiện có hai dạng: P0/P1 được lặp lại theo chu kỳ trên, và có alert bậc thang (`OutboxLagging` P2 → `OutboxStalled` P1, cùng `family`; bậc cao inhibit bậc thấp). Pager hoặc on-call rotation là PLANNED.

## 3. Routing và inhibition (`alertmanager/alertmanager.yml`)

```
alertname=Watchdog         → watchdog (null)         [tools/obs-watchdog.py kiểm nó còn sống]
priority=P0|P1             → alert-critical          continue: true
channel=payment            → alerts-payment
channel=security           → alerts-security
channel=infrastructure     → alerts-infrastructure
channel=media              → alert-media
channel=services | khác    → alerts-services         (mặc định)
group_by: [alertname, service, env] · send_resolved: true
```

**Dedup và grouping:** Alertmanager gom theo `alertname`, `service` và `env`. Cùng một alert từ nhiều instance chỉ thành một tin nhắn, và tin nhắn chỉ được gửi lại khi nhóm thay đổi hoặc tới `repeat_interval`.

| Inhibition | Lý do |
|---|---|
| `ServiceDown{service=X}` ẩn mọi alert khác của X | Service chết thì đã giải thích hết |
| `PostgresDown` ẩn các alert P1–P3 của kênh services, payment, media | Hệ quả của DB chết |
| `LiveKitDown` ẩn các alert khác của kênh media | Hệ quả của SFU chết |
| `…FastBurn` ẩn `…SlowBurn` cùng `slo` | Cùng một sự cố |
| P0/P1 ẩn P2/P3 cùng `family` và `service` | Bậc thang escalation |

Cả 5 luật được kiểm trên một Alertmanager tạm (`tools/obs-verify.py`, bước inhibition).

**Mỗi kênh Slack một webhook:** `secrets/slack_<receiver>` (gitignored). Hiện cả 6 file chứa cùng một URL do owner cung cấp; title của tin nhắn ghi `→ #channel`. Owner tạo một Incoming Webhook cho từng kênh rồi ghi đè file tương ứng; không cần sửa config.

## 4. Danh mục theo kênh

`#alert-critical` không có rule riêng. Nó nhận bản sao của mọi alert P0/P1 dưới đây.

### #alerts-payment (18)

| Priority | Alert | Owner | Điều kiện | for | User impact | Runbook |
|---|---|---|---|---|---|---|
| P0 | `LedgerImbalance` | team-commerce | `ledger_reconcile_imbalance_units != 0 or ledger_reconcile_mismatched_accounts > 0` | — | Coin balances may be wrong; money correctness is broken. Freeze manual adjustments until it is explained. | [#ledger](runbooks.md#ledger) |
| P1 | `GiftSendErrorBudgetFastBurn` | team-commerce | `sli:gift_send:error_ratio:rate1h > (14.4 * 0.001) and sli:gift_send:error_ratio:rate5m > (14.4 * 0.001)` | 2m | Viewers cannot send gifts during live broadcasts; Coins are not debited for failed sends. | [#gift-send](runbooks.md#gift-send) |
| P1 | `InvoicePaidNotActivated` | team-payments | `max by (service, saga, step) (saga_open_oldest_seconds{saga="invoicepay.v1", step="apply_invoice"}) > 300` | 3m | A user or community paid for a plan that is not active yet. | [#paid-not-delivered](runbooks.md#paid-not-delivered) |
| P1 | `PaymentFailureRateHigh` | team-payments | `( sum(increase(payment_intent_transitions_total{to="FAILED"}[10m])) / clamp_min(sum(increase(payment_intent…` | — | Users cannot top up Coins or pay invoices; checkouts end in an error. | [#payment-failures](runbooks.md#payment-failures) |
| P1 | `PaymentLateSuccessUnrefunded` | team-payments | `max(payment_late_success_unrefunded) > 0` | — | A user was charged for an order that had already closed, and has not been refunded. | [#payment-late-success](runbooks.md#payment-late-success) |
| P1 | `PaymentProviderUnavailable` | team-payments | `max(circuit_breaker_state{service="payment", target="payos"}) == 2 or ( sum(rate(payment_provider_calls_tot…` | 2m | New checkouts return "processing" and links may not open; nobody is charged twice and late payments are refunded. | [#payment-provider-down](runbooks.md#payment-provider-down) |
| P1 | `PaymentRefundFailed` | team-payments | `max(payment_refunds_failed) > 0` | — | A user paid and got neither the item nor the money back. | [#payment-refund-failed](runbooks.md#payment-refund-failed) |
| P1 | `PaymentWebhookAmountMismatch` | team-payments | `sum(increase(payment_webhooks_total{outcome="inbox_amount_mismatch"}[15m])) > 0` | — | One payer's payment is held unapplied until an operator reconciles it. | [#payment-amount-mismatch](runbooks.md#payment-amount-mismatch) |
| P1 | `SagaFailed` | team-payments | `sum by (service, saga) (increase(saga_transitions_total{phase="END", outcome="FAILED"}[30m])) > 0` | — | One purchase is half done; the user may have paid without receiving the item, or the reverse. | [#saga](runbooks.md#saga) |
| P1 | `SagaStepStuck` | team-payments | `sum by (service, saga, step) (increase(saga_transitions_total{outcome="STUCK"}[15m])) > 0` | — | A paid order is not being completed (no Coins, no plan, or the order is not closed). | [#saga](runbooks.md#saga) |
| P1 | `TopupPaidNotCredited` | team-commerce | `max by (service, saga, step) (saga_open_oldest_seconds{saga="topup.v1", step="credit_coins"}) > 120` | 3m | A user paid and has not received their Coins. | [#paid-not-delivered](runbooks.md#paid-not-delivered) |
| P2 | `GiftSendErrorBudgetSlowBurn` | team-commerce | `sli:gift_send:error_ratio:rate6h > (6 * 0.001) and sli:gift_send:error_ratio:rate30m > (6 * 0.001)` | 15m | Some gift sends fail; the budget runs out within the month at this rate. | [#gift-send](runbooks.md#gift-send) |
| P2 | `PaymentReconcileUnresolved` | team-payments | `max(payment_reconcile_unresolved) > 0` | 10m | These payers do not know yet whether they were charged. | [#payment-reconcile](runbooks.md#payment-reconcile) |
| P2 | `PaymentWebhookInboxLagging` | team-payments | `max(payment_webhook_oldest_pending_seconds) > 60` | 5m | Paid orders are confirmed late (Coins and plan activation are delayed). | [#payment-webhook-inbox](runbooks.md#payment-webhook-inbox) |
| P2 | `RefundInFlightTooLong` | team-payments | `max by (service, saga, step) (saga_open_oldest_seconds{state="COMPENSATING"}) > 1800` | 5m | A refund owed to a user is delayed. | [#saga](runbooks.md#saga) |
| P2 | `SagaCompensationsHigh` | team-payments | `sum by (service, saga) (rate(saga_transitions_total{phase="END", outcome="COMPENSATED"}[15m])) / clamp_min(…` | 15m | Purchases are being rolled back (and refunded); users see failed checkouts. | [#saga](runbooks.md#saga) |
| P2 | `SagaInstancesFailedOpen` | team-payments | `max by (service, saga) (saga_failed_instances) > 0` | 5m | Purchases are left half done until an operator resolves them. | [#saga](runbooks.md#saga) |
| P3 | `PaymentLateSuccessRefunds` | team-payments | `sum(increase(payment_refunds_total{reason="LATE_PAYMENT", outcome="requested"}[1h])) >= 3` | — | Users paid too late, were refunded, and must buy again. | [#payment-late-success](runbooks.md#payment-late-success) |

### #alerts-security (14)

| Priority | Alert | Owner | Điều kiện | for | User impact | Runbook |
|---|---|---|---|---|---|---|
| P1 | `InternalAuthRejected` | team-security | `sum by (service) (increase(grpc_server_handled_total{code="Unauthenticated"}[5m])) > 0` | — | Calls between services fail closed (authorization denies); if it is an intrusion attempt, nothing was served. | [#internal-auth-rejected](runbooks.md#internal-auth-rejected) |
| P1 | `PaymentWebhookSignatureFailures` | team-payments | `sum by (provider) (increase(payment_webhook_signature_failures_total[5m])) >= 5` | — | If the key is wrong, real payments are confirmed only by the reconciler (minutes late). If forged, nobody is credited. | [#payment-webhook-signature](runbooks.md#payment-webhook-signature) |
| P2 | `AuthRejectionsSpike` | team-security | `sum by (service) (rate(http_server_requests_total{code=~"401\|403"}[5m])) / clamp_min(sum by (service) (rate…` | 5m | If it is a bug (issuer, client id, JWKS), signed-in users are locked out. If it is an attack, it is being refused. | [#auth-rejections](runbooks.md#auth-rejections) |
| P2 | `LoginFailuresSpike` | team-security | `sum(rate(http_server_requests_total{service="identity", route="POST /auth/login", code=~"4.."}[5m])) * 60 > 30` | 5m | Possible credential stuffing. Real users may be locked out for 15 minutes by the Identity lockout. | [#login-failures](runbooks.md#login-failures) |
| P2 | `RefreshTokenReuse` | team-security | `increase(identity_auth_refresh_reuse_total[10m]) >= 3` | — | Possible session theft; the affected sessions are revoked and those users must sign in again. | [#refresh-reuse](runbooks.md#refresh-reuse) |
| P2 | `SecretInLogs` | team-security | `sum(increase(otelcol_processor_filter_logs_filtered{job="otel-collector"}[15m])) > 0` (và lần xuất hiện đầu tiên) | — | Nothing left the machine through logs, but a credential may sit in a local log file. | [#secret-in-logs](runbooks.md#secret-in-logs) |
| P2 | `AuthEmailSendFailing` | team-identity | `increase(identity_auth_email_send_failures_total[15m]) >= 3` | — | New users cannot verify their email and nobody can reset a password. | [#auth-email](runbooks.md#auth-email) |
| P3 | `RateLimitedSpike` | team-security | `sum by (service) (rate(http_server_requests_total{code="429"}[5m])) * 60 > 60` | 10m | A client is being throttled (abuse, or a buggy retry loop in the web app). | [#rate-limited](runbooks.md#rate-limited) |
| P2 | `OpsIntrospectionUnavailable` | team-identity | `sum by (service) (increase(ops_introspect_requests_total{result="unavailable"}[5m])) >= 3` | 5m | Operators cannot run any write on the service (refund retry, settlements, suspensions); reads keep working. | [#ops-introspection](runbooks.md#ops-introspection) |
| P3 | `OpsStaffLoginFailures` | team-security | `sum(increase(ops_auth_logins_total{job="identity", result=~"invalid\|locked"}[15m])) >= 10` | — | Someone is guessing staff credentials, or a staff member is locked out of the Operations Center for 15 minutes. | [#ops-login-failures](runbooks.md#ops-login-failures) |
| P3 | `OpsAuditRetentionStalled` | team-identity | `(time() - max(ops_audit_retention_last_run_timestamp_seconds{job="identity"})) > 7200 and … > 0` | 15m | Operator audit rows older than 365 days are not deleted on time; nothing is lost. | [#ops-audit-retention](runbooks.md#ops-audit-retention) |
| P2 | `OpsApprovalExecutionStuck` | team-identity | `max(ops_approvals_executing_stuck{job="identity"}) > 0` | 10m | An approved action (refund, settlement, staff change) may or may not have run; asking again could run it twice. | [#ops-approvals](runbooks.md#ops-approvals) |
| P3 | `OpsApprovalsStale` | team-security | `max by (domain) (ops_approvals_oldest_pending_age_seconds{job="identity"}) > 43200` | 5m | The request expires 24 hours after it was made and the operator has to ask again. | [#ops-approvals](runbooks.md#ops-approvals) |
| P3 | `OpsApprovalReconcilerStalled` | team-identity | `(time() - max(ops_approvals_reconcile_last_run_timestamp_seconds{job="identity"})) > 600 and … > 0` | 5m | Approvals are not expired on time and the other approval alerts are blind; a claim still refuses an expired approval. | [#ops-approvals](runbooks.md#ops-approvals) |

### #alerts-infrastructure (24)

| Priority | Alert | Owner | Điều kiện | for | User impact | Runbook |
|---|---|---|---|---|---|---|
| P0 | `PostgresDown` | team-platform | `max(pg_up) == 0` | 1m | All writes and most reads fail across every service. Payments wait, and the outboxes stop. | [#postgres-down](runbooks.md#postgres-down) |
| P1 | `AlertNotificationsFailing` | team-platform | `sum by (integration) (increase(alertmanager_notifications_failed_total[10m])) > 0` | — | On-call may not be receiving alerts (a wrong or revoked webhook, or Slack is down). | [#alert-delivery](runbooks.md#alert-delivery) |
| P1 | `LocalStackDown` | team-platform | `max(sqs_exporter_up) == 0` | 3m | Domain events stop (outboxes wait, notifications, search indexing and sagas stall); uploads and media files fail. | [#localstack](runbooks.md#localstack) |
| P1 | `PrometheusNotificationsDropped` | team-platform | `increase(prometheus_notifications_dropped_total[10m]) > 0 or increase(prometheus_notifications_errors_total…` | — | Firing alerts may not reach Slack. | [#alert-delivery](runbooks.md#alert-delivery) |
| P1 | `RedisDown` | team-platform | `redis_up == 0` | 1m | Rate limits fail closed, leaderboards and caches are empty, and live presence breaks (redis-live). | [#redis-down](runbooks.md#redis-down) |
| P2 | `CollectorDroppingTelemetry` | team-platform | `sum by (exporter) (rate({__name__=~"otelcol_exporter_send_failed_(spans\|log_records\|metric_points)(_total)?…` | 5m | Traces and logs for this period are incomplete. | [#collector-backpressure](runbooks.md#collector-backpressure) |
| P2 | `CollectorQueueFilling` | team-platform | `max by (exporter) (otelcol_exporter_queue_size) / max by (exporter) (otelcol_exporter_queue_capacity) > 0.7` | 5m | Its backend (Jaeger or Loki) is down or slow; at 100 % new traces and logs are dropped. | [#collector-backpressure](runbooks.md#collector-backpressure) |
| P2 | `EdgeErrorRateHigh` | team-platform | `sum by (service) (rate(traefik_service_requests_total{code=~"5.."}[5m])) / clamp_min(sum by (service) (rate…` | 5m | Users reaching this route through the gateway see errors. | [#edge-errors](runbooks.md#edge-errors) |
| P2 | `ElasticsearchClusterRed` | team-ai | `max(elasticsearch_cluster_health_status{color="red"}) == 1` | 5m | Search and Ask miss part of the history or fail. | [#elasticsearch](runbooks.md#elasticsearch) |
| P2 | `ElasticsearchDown` | team-ai | `max(elasticsearch_node_stats_up) == 0` | 3m | Search and Ask fail; the search indexer leaves events on SQS until it is back. | [#elasticsearch](runbooks.md#elasticsearch) |
| P2 | `InfraExporterDown` | team-platform | `up{job=~"postgres\|redis\|traefik\|sqs"} == 0` | 3m | No direct impact, but a real outage of … would not be detected. | [#telemetry-gap](runbooks.md#telemetry-gap) |
| P2 | `LokiIngestionErrors` | team-platform | `sum(rate(loki_request_duration_seconds_count{route=~"otlp_v1_logs\|loki_api_v1_push\|/logproto.Pusher/Push", …` | 5m | Logs queue in the Collector, and are dropped once its queue is full. | [#collector-backpressure](runbooks.md#collector-backpressure) |
| P2 | `PostgresConnectionsHigh` | team-platform | `sum(pg_stat_activity_count) / max(pg_settings_max_connections) > 0.8` | 5m | New connections will soon be refused, and requests will fail with 5xx. | [#postgres-connections](runbooks.md#postgres-connections) |
| P2 | `PostgresDeadlocks` | team-platform | `sum by (datname) (increase(pg_stat_database_deadlocks[10m])) > 0` | — | Some transactions were aborted and retried or failed (a lock-ordering bug). | [#postgres-deadlocks](runbooks.md#postgres-deadlocks) |
| P2 | `RedisMemoryHigh` | team-platform | `redis_memory_used_bytes / (redis_memory_max_bytes > 0) > 0.9` | 5m | Keys start being evicted (cached leaderboards, presence). | [#redis-memory](runbooks.md#redis-memory) |
| P2 | `RuleEvaluationFailures` | team-platform | `sum by (rule_group) (increase(prometheus_rule_evaluation_failures_total[10m])) > 0` | — | The alerts in that group are blind. | [#rule-failures](runbooks.md#rule-failures) |
| P2 | `SqsDeadLetters` | team-platform | `sum by (queue) (sqs_queue_messages{kind="dlq", state="visible"}) > 0` | 5m | The consumer of this queue skipped these events (a missed notification, index update or saga step) until they are replayed. | [#sqs-backlog](runbooks.md#sqs-backlog) |
| P2 | `SqsQueueBacklog` | team-platform | `min_over_time(sqs_queue_messages{kind="main", state="visible", queue!="glitch-local-realtime"}[15m]) > 100` | 5m | Its consumer lags; notifications, search updates or saga steps arrive late. | [#sqs-backlog](runbooks.md#sqs-backlog) |
| P2 | `TelemetryBackendDown` | team-platform | `up{job=~"otel-collector\|loki\|jaeger\|alertmanager\|grafana"} == 0` | 3m | No user impact (telemetry is asynchronous), but diagnosis is blind: … data is missing or buffered. | [#telemetry-backend-down](runbooks.md#telemetry-backend-down) |
| P2 | `TelemetryGap` | team-platform | `label_replace(max(up{job="payment", unit="outbox-relay"}) == 1 unless on () count(payment_refunds_failed), …` | 10m | Money-flow alerts for this source cannot fire; payment or ledger problems would go unseen. | [#telemetry-gap](runbooks.md#telemetry-gap) |
| P2 | `TraefikConfigReloadFailed` | team-platform | `max(traefik_config_last_reload_success) == 0` | 2m | New or changed routes are not live. | [#edge-errors](runbooks.md#edge-errors) |
| P3 | `ElasticsearchHeapHigh` | team-ai | `max(elasticsearch_jvm_memory_used_bytes{area="heap"}) / max(elasticsearch_jvm_memory_max_bytes{area="heap"}) > 0.9` | 15m | Searches slow down and the node may stop with an out-of-memory error. | [#elasticsearch](runbooks.md#elasticsearch) |
| P3 | `MetricsCardinalityHigh` | team-platform | `prometheus_tsdb_head_series > 150000` | 15m | Memory and query cost grow; a high-cardinality label probably slipped in. | [#cardinality](runbooks.md#cardinality) |
| P3 | `RedisEvictions` | team-platform | `increase(redis_evicted_keys_total[10m]) > 0` | — | Caches are colder; correctness is unaffected because Redis is never the source of truth. | [#redis-memory](runbooks.md#redis-memory) |

### #alerts-services (67)

| Priority | Alert | Owner | Điều kiện | for | User impact | Runbook |
|---|---|---|---|---|---|---|
| P1 | `LoginErrorBudgetFastBurn` | team-identity | `sli:login:error_ratio:rate1h > (14.4 * 0.005) and sli:login:error_ratio:rate5m > (14.4 * 0.005)` | 2m | People cannot sign in; existing sessions keep working until their token expires. | [#login](runbooks.md#login) |
| P1 | `MessageSendErrorBudgetFastBurn` | team-messaging | `sli:message_send:error_ratio:rate1h > (14.4 * 0.001) and sli:message_send:error_ratio:rate5m > (14.4 * 0.001)` | 2m | Members cannot post in channels and threads; the composer shows a send error. | [#message-send](runbooks.md#message-send) |
| P1 | `OutboxStalled` | team-platform | `outbox_oldest_pending_seconds > 300` | 5m | Events stop flowing; for payment and commerce this delays crediting, refunds and notifications. | [#outbox](runbooks.md#outbox) |
| P1 (tier 1) / P2 | `ServiceDown` | registry (`glitch:service_owner`) | `label_replace(max by (job) (up{job=~"gateway-auth\|identity\|community\|messaging\|payment\|commerce\|realtime\|su…` | 2m | Every feature served by … fails; callers degrade or fail through their breakers. | [#service-down](runbooks.md#service-down) |
| P3 | `DatabaseSlowQueries` | team-platform | `sum by (service, op) (rate(db_slow_queries_total[5m])) * 60 > 6` | 10m | Screens that use this read feel slow, and it holds database connections others wait for. | [#database-slow](runbooks.md#database-slow) |
| P2 | `DatabasePoolWaiting` | team-platform | `sum by (service) (rate(db_pool_empty_acquire_wait_seconds_total[5m])) / sum by (service) (rate(db_pool_empty_acquire_total[5m])) > 0.1` | 5m | Everything in … that reads or writes is slow; requests are refused next if this grows. | [#database-pool](runbooks.md#database-pool) |
| P2 | `DatabaseErrors` | team-platform | `sum by (service, code) (rate(db_errors_total{code!="canceled"}[5m])) * 60 > 6` | 5m | Requests in … fail or time out. | [#database-errors](runbooks.md#database-errors) |
| P2 | `RequestsShed` | team-platform | `sum by (service) (rate(http_server_shed_total[5m])) * 60 > 30` | 2m | Some people see a busy message and retry; the requests that are accepted stay fast. | [#overload](runbooks.md#overload) |
| P2 | `CircuitOpen` | team-platform | `circuit_breaker_state == 2` | 1m | Features that need … degrade or fail fast in …. | [#degradation](runbooks.md#degradation) |
| P2 | `GrpcErrorRateHigh` | team-platform | `service:grpc_errors:ratio5m > 0.05 and on (service) sum by (service) (rate(grpc_server_handled_total[5m])) …` | 5m | Callers that need … (authorization, profiles) fail closed, so users are denied access or see errors. | [#error-rate](runbooks.md#error-rate) |
| P2 | `LensAskErrorBudgetFastBurn` | team-ai | `sli:lens_ask:error_ratio:rate1h > (14.4 * 0.01) and sli:lens_ask:error_ratio:rate5m > (14.4 * 0.01)` | 2m | People asking Lens in a channel get an error instead of an answer; sources and settings still work. | [#lens-ask](runbooks.md#lens-ask) |
| P2 | `MessageSendErrorBudgetSlowBurn` | team-messaging | `sli:message_send:error_ratio:rate6h > (6 * 0.001) and sli:message_send:error_ratio:rate30m > (6 * 0.001)` | 15m | A small share of messages fail to send. | [#message-send](runbooks.md#message-send) |
| P2 | `MessageSendSlow` | team-messaging | `sli:message_send:latency_p99:5m > 0.5` | 10m | Messages appear late for the sender and for everyone in the channel. | [#message-send](runbooks.md#message-send) |
| P2 | `LensPurgeOverdue` | team-ai | `max(lens_purge_oldest_age_seconds{job="lens"}) > 300` | 1m | The source no longer answers (Ask filters it), but its chunks are still stored in Postgres or Elasticsearch past the privacy promise. | [#lens-purge](runbooks.md#lens-purge) |
| P2 | `LensPurgeStalled` | team-ai | `(time() - max(lens_worker_last_run_timestamp_seconds{job="lens", role="purge"})) > 300 and on () max(up{job="l…` | 5m | Removed sources and disabled channels are not purged; their content stays stored until the loop runs again. | [#lens-purge](runbooks.md#lens-purge) |
| P2 | `ModerationWorkerStalled` | team-ai | `(time() - max(moderation_worker_last_ok_timestamp_seconds{job="moderation"})) > 300 and on () max(up{job="moderation", unit="worker"}) == 1` | 5m | New messages are not checked against the community's rules or by AI; messages are still sent and people can still report them. | [#moderation-worker](runbooks.md#moderation-worker) |
| P2 | `ServiceCrashLogged` | team-platform | Loki: `sum by (service_name) (count_over_time({service_name=~".+"} \| crash="true" [5m])) > 0` | — | The process stopped or never started; whatever it does is not being done. | [#service-crash-logged](runbooks.md#service-crash-logged) |
| P2 | `OutboxDeadLetters` | team-platform | `outbox_dead_letters > 0` | — | Some downstream effects never happened (a notification, a projection, a callback). | [#outbox](runbooks.md#outbox) |
| P2 | `OutboxLagging` | team-platform | `outbox_oldest_pending_seconds > 5` | 2m | Downstream effects (overlays, notifications, projections) arrive late. | [#outbox](runbooks.md#outbox) |
| P2 | `ServiceErrorRateHigh` | registry (`glitch:service_owner`) | `(service:http_errors:ratio5m > 0.05 and service:http_requests:rate5m > 0.2) * on (service) group_left (owne…` | 5m | Users of … features see errors. | [#error-rate](runbooks.md#error-rate) |
| P2 | `ServiceUnitDown` | team-platform | `(up{job=~"commerce\|broadcast\|realtime\|subscription\|payment", optional!="true"} == 0) and on (job) (max by (…` | 3m | Background work of this unit (relay, sweeps, sagas) stops; events and money flows wait. | [#service-down](runbooks.md#service-down) |
| P2 | `VoiceMemoryPurgeFailing` | team-ai | `sum(increase(voice_memory_purges_total{job="voice-memory", outcome="error"}[30m])) > 0` | — | A deleted meeting's transcript and notes are still stored (privacy promise at risk) until the purge succeeds. | [#voice-memory-purge](runbooks.md#voice-memory-purge) |
| P3 | `CatchupDailyFailing` | team-ai | `sum(increase(catchup_daily_runs_total{job="catchup", outcome="failed"}[1h])) >= 3` | 5m | Some people who turned on the daily digest get none today; on-demand catch-up still works. | [#catchup-worker](runbooks.md#catchup-worker) |
| P3 | `CatchupDigestsDegraded` | team-ai | `sum(rate(catchup_digests_total{job="catchup", outcome="fallback"}[1h])) / clamp_min(sum(rate(catchup_digests_total{job="catchup", outcome=~"ready\|fallback"}[1h])), 1e-9) > 0.5 and …` | 10m | People get a plainer catch-up (ranked points, no written summary); nothing is wrong or missing. | [#catchup-digests](runbooks.md#catchup-digests) |
| P3 | `CatchupOutboxStuck` | team-ai | `max(catchup_outbox_pending{job="catchup"}) > 0` | 30m | People are not notified that their daily digest is ready; the digest page still shows it. | [#catchup-worker](runbooks.md#catchup-worker) |
| P3 | `CatchupWarmerStalled` | team-ai | `(time() - max(catchup_warmer_last_run_timestamp_seconds{job="catchup"})) > 600 and on () max(up{job="catchup", unit="worker"}) == 1` | 10m | Catch-up still works but is slower (segments are summarised on request); daily digests may be late. | [#catchup-worker](runbooks.md#catchup-worker) |
| P3 | `InterpreterCaptionLagHigh` | team-ai | `histogram_quantile(0.95, sum by (le) (rate(speech_final_lag_seconds_bucket{job="interpreter"}[10m]))) > 5 and …` | 10m | Captions lag the conversation; translated captions lag more. | [#interpreter-captions](runbooks.md#interpreter-captions) |
| P3 | `InterpreterSpeechDropped` | team-ai | `sum(rate(speech_gap_seconds_total{job="interpreter", reason=~"QUEUE_FULL\|STT_ERROR"}[10m])) > 0.05` | 10m | Parts of what people say never become captions. | [#interpreter-captions](runbooks.md#interpreter-captions) |
| P3 | `InterpreterTranslationsFailing` | team-ai | `sum by (kind) (rate(interpreter_translations_total{outcome=~"unavailable\|error"}[10m])) / clamp_min(sum by (ki…` | 10m | Readers see "couldn't translate" and live captions show the original only; nothing wrong is shown. | [#interpreter-translation](runbooks.md#interpreter-translation) |
| P3 | `KeyRouteSlow` | team-live | `sli:route:latency_p95:5m{route="POST /v1/broadcasts/{id}/gifts"} > 0.3 or sli:route:latency_p95:5m{route="G…` | 10m | Live interactions (gifts, leaderboards, joining a broadcast) feel sluggish. | [#latency](runbooks.md#latency) |
| P3 | `LensAskErrorBudgetSlowBurn` | team-ai | `sli:lens_ask:error_ratio:rate6h > (6 * 0.01) and sli:lens_ask:error_ratio:rate30m > (6 * 0.01)` | 15m | Some Lens asks fail; the budget runs out within the month at this rate. | [#lens-ask](runbooks.md#lens-ask) |
| P3 | `LensAskModelUnavailable` | team-ai | `sum(increase(lens_asks_total{job="lens", status="FAILED"}[30m])) / clamp_min(sum(increase(lens_asks_total{job=…` | 5m | People asking Lens get "model unavailable"; sources and settings still work. | [#lens-ask](runbooks.md#lens-ask) |
| P3 | `LensAskSlow` | team-ai | `sli:lens_ask:latency_p95:15m > 20` | 15m | Lens answers arrive slowly; nobody is blocked. | [#lens-ask](runbooks.md#lens-ask) |
| P3 | `LensBudgetExhausted` | team-ai | `sum by (workload) (increase(lens_budget_refusals_total{job="lens"}[1h])) >= 20` | 15m | Asks answer 429 budget_exceeded, or files and syncs wait for the next budget period (DEFERRED). | [#lens-backlog](runbooks.md#lens-backlog) |
| P3 | `LensDiscoveryLagging` | team-ai | `max(lens_discovery_lag_seconds{job="lens"}) > 600` | 10m | Files posted in Lens channels are not picked up yet, so Ask cannot cite them. | [#lens-backlog](runbooks.md#lens-backlog) |
| P3 | `LensEventsFailing` | team-ai | `sum(increase(lens_events_total{job="lens", outcome="failed"}[15m])) >= 3` | 5m | New files wait for the 15-minute reconciliation, and files of deleted messages keep serving until the hourly recheck. | [#lens-backlog](runbooks.md#lens-backlog) |
| P3 | `LensOutboxStuck` | team-ai | `max(lens_outbox_pending{job="lens"}) > 0` | 30m | New sources are not searchable yet and removed ones stay in the Search index (Ask still filters them out). | [#lens-ingest](runbooks.md#lens-ingest) |
| P3 | `LensParseBacklog` | team-ai | `max(lens_jobs_oldest_due_seconds{job="lens", kind="PARSE"}) > 1800` | 10m | New files and web pages stay PENDING; Ask answers without them. | [#lens-backlog](runbooks.md#lens-backlog) |
| P3 | `LensParserFailing` | team-ai | `sum(increase(lens_parse_total{job="lens", outcome=~"timeout\|parser_crashed\|parser_error"}[1h])) >= 5` | 5m | Those files show as ERROR and are not searchable by Ask; other files keep working. | [#lens-ingest](runbooks.md#lens-ingest) |
| P3 | `LensSyncFailing` | team-ai | `sum by (kind) (increase(lens_sync_total{job="lens", outcome=~"error\|unavailable"}[1h])) >= 5` | 10m | Connected repos or web pages go stale; Ask answers from the last synced content. | [#lens-ingest](runbooks.md#lens-ingest) |
| P3 | `LensWorkerLoopStalled` | team-ai | `(time() - max by (role) (lens_worker_last_run_timestamp_seconds{job="lens", role=~"discovery\|parse\|sync"})) …` | 5m | Lens stops picking up files, parsing or syncing repos; Ask answers from what was indexed before. | [#lens-backlog](runbooks.md#lens-backlog) |
| P3 | `LensRetentionStalled` | team-ai | `(time() - max(lens_worker_last_run_timestamp_seconds{job="lens", role="cleanup"})) > 7200 and on () max(up{job="lens", unit="worker"}) == 1` | 15m | Asks older than 7 days and audit rows older than 30 days are not deleted, so Lens keeps data past its promised retention. | [#lens-retention](runbooks.md#lens-retention) |
| P3 | `LoginSlow` | team-identity | `sli:login:latency_p95:5m > 1.5` | 10m | Sign-in feels slow; nobody is blocked. | [#login](runbooks.md#login) |
| P3 | `ErrorLogBurst` | team-platform | Loki: `sum by (service_name) (count_over_time({service_name=~".+"} \| severity_text="ERROR" [10m])) > 30` | 5m | Something fails repeatedly; the messages say what. | [#error-log-burst](runbooks.md#error-log-burst) |
| P3 | `ModerationActionsFailing` | team-ai | `sum by (dependency) (increase(moderation_dependency_errors_total{job="moderation"}[15m])) > 10` | 5m | Harmful messages stay visible until the retry succeeds; after five tries the message goes to the dead-letter queue. | [#moderation-worker](runbooks.md#moderation-worker) |
| P3 | `ModerationAiUnavailable` | team-ai | `sum by (stage) (increase(moderation_ai_skipped_total{job="moderation"}[30m])) > 20` | 10m | Only word lists, link rules and flood limits protect communities; the rest needs people's reports. | [#moderation-ai](runbooks.md#moderation-ai) |
| P3 | `ModerationOverturnedHigh` | team-ai | `sum by (stage) (increase(moderation_outcomes_total{outcome="OVERTURNED"}[24h])) / … > 0.5 and … >= 20` | 30m | Ordinary messages are being flagged or hidden, and moderators lose time on them. | [#moderation-quality](runbooks.md#moderation-quality) |
| P3 | `NotificationPushFailing` | team-messaging | `sum(rate(notification_push_sent_total{job="notification", result=~"retry\|failed"}[15m])) / clamp_min(sum(rate(notification_push_sent_total{job="notification"}[15m])), 1e-9) > 0.2 and …` | 10m | Phones get notifications late or not at all; the in-app inbox still shows every notification. | [#notification-push](runbooks.md#notification-push) |
| P3 | `NotificationPushStalled` | team-messaging | `(time() - max(notification_push_last_run_timestamp_seconds{job="notification"})) > 300 and on () max(up{job="notification", unit="worker"}) == 1` | 5m | Phones stop getting notifications; the in-app inbox still shows every notification. | [#notification-push](runbooks.md#notification-push) |
| P3 | `OutboxPublishFailing` | team-platform | `label_replace(sum by (job) (increase(outbox_publish_failures_total[10m])), "service", "$1", "job", "(.*)") …` | — | None yet, because deliveries retry. Lag or dead letters follow if this continues. | [#outbox](runbooks.md#outbox) |
| P3 | `QaAnswersFailing` | team-ai | `sum(rate(qa_answers_total{job="qa", outcome="failed"}[1h])) / clamp_min(sum(rate(qa_answers_total{job="qa"}[1h])), 1e-9) > 0.2 and …` | 5m | Askers get no suggestion where the community expects one; people answer as usual. | [#qa-answers](runbooks.md#qa-answers) |
| P3 | `QaBotMessagesFailing` | team-ai | `sum(increase(qa_bot_messages_total{job="qa", outcome=~"rejected\|unavailable"}[30m])) > 3` | 5m | Channels in PUBLIC_REPLY get no public answer; askers still see a private suggestion when Messaging was down. | [#qa-answers](runbooks.md#qa-answers) |
| P3 | `QaDetectorStalled` | team-ai | `(time() - max(qa_detector_last_poll_timestamp_seconds{job="qa"})) > 300 and on () max(up{job="qa", unit="worker"}) == 1` | 10m | New questions are not detected; no suggestions or public answers until it recovers. | [#qa-detector](runbooks.md#qa-detector) |
| P3 | `RealtimeAdmissionRejecting` | team-realtime | `sum(rate(realtime_ws_admission_rejected_total{job="realtime"}[5m])) * 60 > 30` | 10m | Some users connect a few seconds later than usual; connected users are unaffected. | [#realtime-admission](runbooks.md#realtime-admission) |
| P3 | `SearchChunkBacklogStale` | team-ai | `max(search_dirty_oldest_seconds{job="search"}) > 1800` | 15m | Ask and semantic search answer from older conversations; recent messages are only found by keyword. | [#search-indexing](runbooks.md#search-indexing) |
| P3 | `SearchIndexerFailing` | team-ai | `sum(rate(search_index_events_total{job="search", outcome="failed"}[10m])) / clamp_min(sum(rate(search_index_e…` | 10m | New, edited and deleted messages do not show up (or still show up) in search and Ask until indexing recovers. | [#search-indexing](runbooks.md#search-indexing) |
| P3 | `SearchLensIndexerFailing` | team-ai | `sum(increase(search_lens_events_total{job="search", outcome="failed"}[15m])) >= 3` | 10m | New Lens files and repos are not searchable by Ask, and removed ones stay in the index longer (Lens still filters them out of answers). | [#lens-ingest](runbooks.md#lens-ingest) |
| P3 | `SearchLensHybridDegraded` | team-ai | `sum(rate(search_lens_retrieval_total{job="search", mode="lexical_fallback"}[15m])) / sum(rate(search_lens_retr…` | 15m | Lens still answers, but finds fewer sources for paraphrased and cross-language questions until embeddings recover. | [#lens-hybrid](runbooks.md#lens-hybrid) |
| P3 | `SearchLensVectorsBacklog` | team-ai | `max(search_lens_vectors_missing{job="search", unit="lens-indexer"}) > 500` | 30m | Those chunks are only found by keyword search; Vietnamese questions over English sources miss them. | [#lens-hybrid](runbooks.md#lens-hybrid) |
| P3 | `ServiceLatencyHigh` | registry (`glitch:service_owner`) | `(service:http_latency:p99_5m > 2 and service:http_requests:rate5m > 0.2) * on (service) group_left (owner) …` | 10m | … features feel slow. | [#latency](runbooks.md#latency) |
| P3 | `VoiceMemoryEvidenceRejectedHigh` | team-ai | `sum(increase(voice_memory_evidence_validation_failures_total{job="voice-memory"}[1h])) > 50` | 5m | Fewer decisions and actions are captured; nothing unproven is shown. | [#voice-memory-analysis](runbooks.md#voice-memory-analysis) |
| P3 | `VoiceMemoryFinalizeSlow` | team-ai | `histogram_quantile(0.95, sum by (le) (rate(voice_memory_finalize_duration_seconds_bucket{job="voice-memory"}[1…` | 10m | People wait longer for the report and its notification. | [#voice-memory-analysis](runbooks.md#voice-memory-analysis) |
| P3 | `VoiceMemoryOutboxStuck` | team-ai | `max(voice_memory_outbox_pending{job="voice-memory"}) > 0` | 30m | Participants and assignees are not notified that notes are ready or an action was confirmed. | [#voice-memory-outbox](runbooks.md#voice-memory-outbox) |
| P3 | `VoiceMemorySpeechDropped` | team-ai | `sum(rate(speech_gap_seconds_total{job="voice-memory", reason=~"QUEUE_FULL\|STT_ERROR"}[10m])) > 0.05` | 10m | Parts of meetings are missing from the transcript and notes; reports show the gap. | [#voice-memory-capture](runbooks.md#voice-memory-capture) |
| P3 | `VoiceMemoryTtsFailing` | team-ai | `sum(increase(voice_memory_tts_total{job="voice-memory", outcome=~"error\|unavailable"}[15m])) > 3` | 5m | Read aloud uses the browser voice instead of the server voice (quality varies by browser, no Vietnamese voice on some systems). | [#voice-memory-tts](runbooks.md#voice-memory-tts) |
| P3 | `VoiceMemoryWindowLagHigh` | team-ai | `histogram_quantile(0.95, sum by (le) (rate(voice_memory_window_lag_seconds_bucket{job="voice-memory"}[30m]))) …` | 15m | Live notes, Catch me up and Ask see an older state of the meeting. | [#voice-memory-analysis](runbooks.md#voice-memory-analysis) |
| P3 | `VoiceMemoryWindowsFailing` | team-ai | `sum(rate(voice_memory_windows_total{job="voice-memory", outcome="failed"}[1h])) / clamp_min(sum(rate(voice_mem…` | 5m | Parts of meetings have no notes; reports are marked Partial with the gap shown. | [#voice-memory-analysis](runbooks.md#voice-memory-analysis) |

### #alert-media (7)

| Priority | Alert | Owner | Điều kiện | for | User impact | Runbook |
|---|---|---|---|---|---|---|
| P1 | `BroadcastJoinFailing` | team-live | `sum(rate(http_server_requests_total{service="broadcast", route=~"POST /v1/broadcasts/\\{id\\}/(ticket\|playb…` | 5m | Viewers cannot join live broadcasts. | [#broadcast-join](runbooks.md#broadcast-join) |
| P1 | `LiveKitDown` | team-media | `up{job="livekit"} == 0` | 2m | Voice channels and live broadcasts cannot be joined; rooms in progress drop. | [#livekit-down](runbooks.md#livekit-down) |
| P2 | `ClientPacketLossHigh` | team-media | `( 1 - sum by (context) (rate(webrtc_client_packet_loss_ratio_bucket{direction="inbound", le="0.05"}[10m])) …` | 10m | Listeners and viewers hear gaps and see frozen or blurry video, even if the SFU itself is healthy. | [#media-client-quality](runbooks.md#media-client-quality) |
| P2 | `MediaPacketsDropped` | team-media | `sum(rate(livekit_node_dropped_packets[5m])) > 10` | 5m | The SFU itself is overloaded (CPU or memory limit); every room on it degrades. | [#media-quality](runbooks.md#media-quality) |
| P2 | `MediaQualityPoor` | team-media | `sum(rate(livekit_quality_rating_bucket{le="1"}[10m])) / clamp_min(sum(rate(livekit_quality_rating_count[10m…` | 10m | Many participants hear and see degraded media. | [#media-quality](runbooks.md#media-quality) |
| P2 | `MediaRetransmitRatioHigh` | team-media | `sum(rate(livekit_packet_total{transmission="retransmit"}[5m])) / clamp_min(sum(rate(livekit_packet_total{tr…` | 5m | Choppy audio and frozen video for participants. | [#media-quality](runbooks.md#media-quality) |
| P3 | `ClientRTTHigh` | team-media | `histogram_quantile(0.9, sum by (context, le) (rate(webrtc_client_rtt_seconds_bucket[10m]))) > 0.4 and sum b…` | 15m | Conversations lag (people talk over each other); interactive live features feel slow. | [#media-client-quality](runbooks.md#media-client-quality) |

### (null receiver: Watchdog) (1)

| Priority | Alert | Owner | Điều kiện | for | User impact | Runbook |
|---|---|---|---|---|---|---|
| P3 | `Watchdog` | team-platform | `vector(1)` | — | None. Its absence is the alert (tools/obs-watchdog.py). | [#watchdog](runbooks.md#watchdog) |

## 5. PLANNED: alert chưa có vì thiếu metric

Không có metric giả. Những alert dưới đây chỉ làm được khi nguồn tín hiệu tồn tại.

| Kênh | Alert | Cần metric hoặc nguồn |
|---|---|---|
| media | Log/trace phía client cho phiên voice/live (ai bị ảnh hưởng) | Chưa có; metric client cố ý không mang id |
| services | Outbox Messaging/Community trễ | Relay của hai service này phơi `outbox_oldest_pending_seconds` (trace qua outbox đã có từ R-12) |
| media | TURN/egress lỗi | Metric của LiveKit egress, `mediamtx` |
| services | Tin realtime tới chậm | `realtime_delivery_lag_seconds` |
| services | Search/Ask lỗi hoặc chậm | Rule trên `ai_requests_total`, `ai_latency_seconds` (đã có metric, chưa có rule) |
| services | Notification không tạo thông báo cho `payment.*` | `notification_created_total{type}` |
| infrastructure | Container gần chạm `mem_limit` | cAdvisor |
| security | Operator refund bất thường | Audit trail tập trung ([security-audit.md](security-audit.md)) |
| security | Tài khoản bị khoá hàng loạt | `identity_auth_logins_total{result="locked"}` (đã có metric, chưa có rule) |
