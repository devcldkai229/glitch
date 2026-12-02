# Business observability (GL-ADR-061)

**Thành công kỹ thuật** (HTTP 2xx, gọi PSP thành công) không đồng nghĩa với **thành công nghiệp vụ** (người dùng nhận được thứ họ đã trả tiền, tin nhắn tới người nhận). Mỗi domain đo cả hai. Khi hai loại tín hiệu lệch nhau, đó chính là lỗi cần tìm.

Telemetry không bao giờ là nguồn sự thật tài chính. Gauge nghiệp vụ được đọc **từ** các bảng sự thật (`saga_instances`, `payment_*`, `ledger_entries`). Runbook luôn đối chiếu lại với bảng.

## 1. Thanh toán và tiền (IMPLEMENTED)

| Câu hỏi nghiệp vụ | Tín hiệu kỹ thuật | Tín hiệu nghiệp vụ | Alert |
|---|---|---|---|
| Đã trả tiền thì có nhận Coin không? | `POST /v1/topups` 2xx | `saga_open_oldest_seconds{saga="topup.v1",step="credit_coins"}` | `TopupPaidNotCredited` (P1) |
| Đã trả invoice thì plan có được kích hoạt không? | checkout 2xx | `saga_open_oldest_seconds{saga="invoicepay.v1",step="apply_invoice"}` | `InvoicePaidNotActivated` (P1) |
| Có ai bị nợ tiền không? | refund API 2xx | `payment_refunds_failed`, `payment_late_success_unrefunded` | `PaymentRefundFailed`, `PaymentLateSuccessUnrefunded` (P1) |
| Sổ cái có cân không? | — | `ledger_reconcile_imbalance_units`, `ledger_reconcile_mismatched_accounts` | `LedgerImbalance` (P0) |
| PSP có xác nhận đủ không? | `payment_provider_calls_total{outcome}` | `payment_reconcile_unresolved` | `PaymentProviderUnavailable`, `PaymentReconcileUnresolved` |
| Webhook có được áp dụng không? | `payment_webhooks_total{outcome}` | `payment_webhook_oldest_pending_seconds` | `PaymentWebhookInboxLagging` |
| Có ai giả mạo "đã trả" không? | 401 trên webhook | `payment_webhook_signature_failures_total` | `PaymentWebhookSignatureFailures` (security) |
| Saga có kết thúc đúng không? | — | `saga_transitions_total{phase="END",outcome}`, `saga_failed_instances`, `saga_open_instances` | `SagaFailed`, `SagaStepStuck`, `SagaCompensationsHigh`, `SagaInstancesFailedOpen`, `RefundInFlightTooLong` |
| Gửi quà có thành công không? | `POST …/gifts` không 5xx | SLO 99,9 % + outbox lag (overlay, leaderboard) | `GiftSend*Burn`, `OutboxLagging` |

## 2. Messaging (PARTIAL)

| Câu hỏi | Hiện có | PLANNED |
|---|---|---|
| Gửi tin có thành công không? | SLO trên `POST /v1/channels/{cid}/messages` | — |
| Tin có tới người nhận đang online không? | — | `messaging_fanout_delivered_total` / `realtime_frames_sent_total`, độ trễ gửi tới lúc nhận (`realtime_delivery_lag_seconds`) |
| Outbox của Messaging có trễ không? | Trace xuyên outbox (R-12, IMPLEMENTED) | `outbox_oldest_pending_seconds{service="messaging"}`: relay của Messaging cần phơi gauge này |

## 3. Community (PLANNED)

- Tỉ lệ authz bị từ chối: hiện có gián tiếp qua `grpc_server_handled_total{code="PermissionDenied"}`.
- Lời mời được chấp nhận, ban, chuyển quyền sở hữu: counter theo `outcome`.

## 4. Notification (PLANNED)

- Có thông báo thanh toán cho mỗi `payment.succeeded`/`refunded` không? Đối chiếu `notification_created_total{type="PAYMENT"}` với `payment_intent_transitions_total{to="SUCCEEDED"}`. Nếu lệch kéo dài thì người dùng không biết mình đã bị trừ tiền.

## 5. Live và media (PARTIAL)

- Viewer có vào xem được không: alert `BroadcastJoinFailing` (ticket/playback 5xx). IMPLEMENTED.
- Chất lượng media phía SFU: retransmit, drop, quality rating. IMPLEMENTED.
- Chất lượng phía người nghe/xem (getStats: loss, jitter, RTT, freeze): IMPLEMENTED (`webrtc_client_*`, `ClientPacketLossHigh`, `ClientRTTHigh`). Đây là tín hiệu nghiệp vụ thật, vì SFU khoẻ vẫn có thể đi cùng viewer bị giật.

## 6. Quy tắc

- Gauge nghiệp vụ phải có alert "thiếu dữ liệu" (`TelemetryGap`).
- Không đặt id nghiệp vụ vào nhãn. Chỉ đặt `saga`, `step`, `state`, `reason`, `outcome`.
- Alert nghiệp vụ ghi "user impact" bằng ngôn ngữ của người dùng ("đã trả tiền nhưng chưa nhận Coin"), không ghi bằng ngôn ngữ kỹ thuật.
