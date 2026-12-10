# SLO Catalog (GL-ADR-061)

Mỗi SLO gắn với một **hành trình người dùng**, có SLI đo được bằng metric thật, mục tiêu tính trên 30 ngày, và alert burn-rate. Số liệu local chỉ dùng để chẩn đoán; mục tiêu là cho production.

## 1. Error budget và burn rate

- **Budget** = 1 − mục tiêu. Với 99,9 %, budget là 0,1 % số request, tương đương khoảng 43 phút downtime mỗi 30 ngày.
- **Burn rate** = tỉ lệ lỗi hiện tại / budget. Burn 1× tiêu hết budget đúng trong 30 ngày.
- **Multi-window, multi-burn-rate:** alert chỉ bắn khi **cả** cửa sổ dài lẫn cửa sổ ngắn cùng vượt ngưỡng. Cửa sổ dài chứng tỏ đây là vấn đề thật, không phải một spike. Cửa sổ ngắn chứng tỏ nó vẫn đang diễn ra, nên alert tự resolve nhanh.

| Loại | Cửa sổ | Burn | Tiêu bao nhiêu budget | Priority |
|---|---|---|---|---|
| Fast | 1 h và 5 m | 14,4× | 2 % trong 1 h (hết budget sau khoảng 2 ngày) | P1 |
| Slow | 6 h và 30 m | 6× | 5 % trong 6 h | P2 |

Tỉ lệ lỗi được ghi là 0, không phải rỗng, khi có traffic mà không có 5xx (`or vector(0)`). Mẫu số dùng `clamp_min(…, 1e-9)`, để lúc không có traffic thì không chia cho 0.

## 2. Catalog

| Hành trình | SLI (good / total) | Mục tiêu | Alert | Trạng thái |
|---|---|---|---|---|
| **Đăng nhập** | `POST /auth/login` không 5xx (4xx do sai mật khẩu là "good") | 99,5 % (hash mật khẩu và gửi mail là đường nặng nhất) | `LoginErrorBudgetFastBurn` | **IMPLEMENTED** |
| Đăng nhập: latency | p95 `POST /auth/login` | < 1,5 s | `LoginSlow` | **IMPLEMENTED** |
| **Gửi tin nhắn** | `POST /v1/channels/{cid}/messages` không 5xx | 99,9 % | `MessageSendErrorBudgetFastBurn`, `…SlowBurn` | **IMPLEMENTED** |
| Gửi tin nhắn: latency | p99 | < 500 ms | `MessageSendSlow` | **IMPLEMENTED** |
| **Nhận tin realtime** | Tin tới client online trong 1 s, từ commit tới frame WebSocket | 99 % | — | **PLANNED**: cần `realtime_delivery_lag_seconds` |
| **Gửi quà khi xem live** | `POST /v1/broadcasts/{id}/gifts` không 5xx | 99,9 % | `GiftSendErrorBudgetFastBurn`, `…SlowBurn` | **IMPLEMENTED** |
| Gửi quà: latency | p95 | < 300 ms | `KeyRouteSlow` | **IMPLEMENTED** |
| Overlay quà và bảng xếp hạng | outbox chờ lâu nhất | < 5 s | `OutboxLagging`, `OutboxStalled` | **IMPLEMENTED** |
| **Vào xem live** | `ticket` / `playback` không 5xx | 99,5 % | `BroadcastJoinFailing` (ngưỡng 5 %) | **PARTIAL**: ngưỡng tĩnh, chưa có burn-rate |
| Vào xem live: latency | p95 `ticket` / `playback` | < 250 ms | `KeyRouteSlow` | **IMPLEMENTED** |
| **Chất lượng voice/video** | báo cáo client có loss ≤ 5 % (getStats); rating SFU không "poor" | 95 % | `ClientPacketLossHigh`, `ClientRTTHigh`, `MediaQualityPoor` | **PARTIAL**: ngưỡng tĩnh, chưa có burn-rate |
| **Nạp Coin** | top-up đã trả được cộng Coin trong 2 phút | 99,9 % | `TopupPaidNotCredited` | **PARTIAL**: alert theo tuổi đơn chờ; SLI tỉ lệ cần `saga_transitions_total` theo `topup.v1` |
| **Thanh toán invoice** | invoice đã trả được áp trong 5 phút | 99,9 % | `InvoicePaidNotActivated` | **PARTIAL** (như trên) |
| **Hoàn tiền** | refund đúng hạn, không FAILED | 100 % (không có budget) | `PaymentRefundFailed`, `PaymentLateSuccessUnrefunded`, `RefundInFlightTooLong` | **IMPLEMENTED** |
| **Tính đúng của tiền** | sổ cái cân, cache ví đúng | 100 % (không có budget) | `LedgerImbalance` (P0) | **IMPLEMENTED** |
| **Thanh toán qua PSP** | intent mới không FAILED do PSP | 99 % | `PaymentFailureRateHigh`, `PaymentProviderUnavailable` | **PARTIAL**: ngưỡng tĩnh |
| **Thông báo** | thông báo giao dịch tới trong 1 phút | 99 % | — | **PLANNED** |
| **Search và Ask (AI-2)** | `/v1/search` không 5xx; p95 < 1 s; Ask có trích dẫn | 99 % | — | **PLANNED**: có `ai_requests_total`, chưa có rule |
| **Lens Quick Ask (AI-9)** | `POST /v1/channels/{id}/lens/ask` không 5xx và stream không kết thúc `FAILED` (4xx, từ chối vì thiếu bằng chứng là "good") | 99 % (không phải đường cốt lõi: fast burn P2, slow burn P3) | `LensAskErrorBudgetFastBurn`, `…SlowBurn` | **IMPLEMENTED** |
| Lens Quick Ask: latency | p95 thời gian trả lời có model (`lens_ask_duration_seconds`) | < 20 s (model local trên GPU nhỏ) | `LensAskSlow` | **IMPLEMENTED** |
| Lens: độ tươi của nguồn | file mới được nạp và tìm thấy trong 10 phút | 99 % | `LensDiscoveryLagging`, `LensParseBacklog`, `LensEventsFailing` | **PARTIAL**: ngưỡng tĩnh; SLI đầu-cuối cần mốc thời gian từ tin nhắn tới khi index |
| **Upload tệp đính kèm** | presign và scan hoàn tất | 99 % | — | **PLANNED** |

## 3. Thêm một SLO

1. Chọn SLI theo **người dùng**, không theo thành phần ("gửi được tin", không phải "Postgres sống").
2. Viết 4 recording rule `sli:<journey>:error_ratio:rate{5m,30m,1h,6h}` trong `rules/slo.yml`.
3. Viết 2 alert Fast/Slow theo mẫu, có nhãn `slo`. Alertmanager đã có inhibition FastBurn → SlowBurn theo `slo`.
4. Thêm test vượt ngưỡng và test khoẻ vào `rules/tests/alerts_test.yml`.
5. Thêm một dòng vào bảng này, vào [alert-catalog.md](alert-catalog.md), và một runbook.
