# Runbooks (GL-ADR-061)

Mỗi alert trỏ tới một anchor ở đây. Cách đọc một tin nhắn Slack:

1. **Impact** nói ai đang bị ảnh hưởng.
2. **Dashboard** cho thấy phạm vi.
3. **Logs** là truy vấn LogQL dán thẳng vào Grafana → Explore → Loki.
4. **Traces** mở Jaeger.
5. Làm theo mục tương ứng dưới đây.

Mọi route nội bộ gọi kèm header `X-Glitch-Internal-Key` của service đó. Không sửa trạng thái tiền trực tiếp trong DB.

**Endpoint local:**
- Grafana: http://localhost:3001
- Prometheus: http://localhost:9090
- Alertmanager: http://localhost:9097
- Jaeger: http://localhost:16686
- Loki: http://localhost:3100

**Silence khi bảo trì có kế hoạch** (ví dụ restart service):

```bash
# 30 minutes, ServiceDown only; always write a reason.
docker exec glitch-alertmanager amtool silence add alertname=ServiceDown --duration=30m \
  --comment="planned restart" --alertmanager.url=http://localhost:9093
```

---

## Tiền và thanh toán

### <a id="ledger"></a>Sổ cái lệch (`LedgerImbalance`, P0)
- **Kiểm:** panel *Ledger imbalance*; log `{service_name="commerce", service_instance_unit="outbox-relay"} |= "reconcile"` cho biết ví nào lệch.
- **Xử lý:**
  - Dừng trả thưởng, refund tay và điều chỉnh tay.
  - Đối chiếu `commerce.ledger_entries` của các ví lệch với cache ví.
  - Không sửa số dư trực tiếp. Chỉ ghi giao dịch `ADJUSTMENT` hai chiều, sau khi đã hiểu nguyên nhân.
- **Đóng khi:** lần đối soát kế tiếp (mỗi 5 phút) trả `imbalance = 0` và `mismatched = 0`.

### <a id="gift-send"></a>Gửi quà lỗi (`GiftSendErrorBudget*Burn`)
- **Kiểm:**
  - Panel *5xx ratio by route* và *Circuit breakers*.
  - Breaker `broadcast` mở nghĩa là Broadcast Control lỗi. Commerce khi đó trả 503 ngay; đó là thiết kế, không phải lỗi.
- **Xử lý:**
  - Tìm trace lỗi của route `POST /v1/broadcasts/{id}/gifts` trong Jaeger, rồi sửa dependency đang hỏng.
  - Coin không bị trừ khi gửi thất bại, nên không cần hoàn.

### <a id="payment-webhook-signature"></a>Webhook sai chữ ký (`PaymentWebhookSignatureFailures`, P1, #alerts-security)
- **Kiểm:** log `{service_name="payment"} |= "signature"`, xem `reason`, `client` và `user_agent`.
- **Xử lý:**
  - Nếu vừa đổi checksum key: so `PAYOS_CHECKSUM_KEY` của Payment với kênh merchant.
  - Nếu không đổi gì: có người đang giả webhook "đã trả". Chặn IP ở edge nếu cần.
  - Tiền không bị ảnh hưởng, vì trạng thái chỉ đổi khi webhook đúng chữ ký hoặc khi hỏi lại PayOS.

### <a id="payment-amount-mismatch"></a>Sai số tiền (`PaymentWebhookAmountMismatch`)
- Webhook đúng chữ ký nhưng số tiền khác intent, nên không được áp dụng (`payment.provider_events.outcome = AMOUNT_MISMATCH`).
- Đối chiếu với giao dịch phía PayOS. Nếu PayOS báo PAID với số tiền khác, cần người quyết (hoàn chênh lệch, hoặc hoàn toàn bộ).

### <a id="payment-failures"></a>Tỉ lệ thanh toán thất bại cao (`PaymentFailureRateHigh`)
- Xem phân bố `failure_code`:
  - `PROVIDER_UNAVAILABLE`, `LINK_NOT_CREATED`: lỗi phía PSP; xem tiếp [#payment-provider-down](#payment-provider-down).
  - `CARD_*`: lỗi phía người dùng hoặc thẻ.

### <a id="payment-provider-down"></a>PSP không trả lời (`PaymentProviderUnavailable`)
- **Hệ thống tự hạ cấp:**
  - Tạo link timeout: intent PENDING với `link_state UNKNOWN`, reconciler tự xử lý.
  - Huỷ: huỷ local.
  - PENDING quá hạn 30 phút: EXPIRED với lý do `PSP_UNREACHABLE`; tiền về muộn thì tự hoàn.
- **Không cần thao tác.** Theo dõi `payment.provider_calls` để biết lúc PSP trả lời lại.

### <a id="payment-reconcile"></a>PSP chưa xác nhận (`PaymentReconcileUnresolved`)
- Reconciler hỏi tiếp tối đa 7 ngày. Nếu PSP đã sống lại mà vẫn không xác nhận, đối chiếu tay với sao kê.

### <a id="payment-refund-failed"></a>Refund FAILED (`PaymentRefundFailed`, P1)
- Người dùng đang bị nợ tiền. Sửa nguyên nhân (PSP), rồi mở Ops Center (`apps/ops`) → Thanh toán → Hoàn tiền và bấm **Thử hoàn lại** (cần vai trò BILLING_OPS).
- **`failure_code: MANUAL_REQUIRED`** (PayOS thật, `PAYOS_REFUND_MODE=manual`; PayOS không có API refund, DRIFT-26). Quy trình hoàn tiền thủ công:
  1. Lấy intent: `GET /internal/v1/intents/{intent_id}` để có số tiền (`amount_minor`, VND), `order_code` và người trả.
  2. Đối chiếu trên trang merchant của PayOS: đơn `order_code` đã PAID, đúng số tiền, lấy thông tin tài khoản người chuyển.
  3. Chuyển khoản **đúng số tiền** từ tài khoản merchant về tài khoản người trả. Ghi lại mã giao dịch ngân hàng. Người thứ hai duyệt lệnh nếu số tiền vượt ngưỡng nội bộ.
  4. Ghi nhận: Ops Center → Thanh toán → Hoàn tiền → **Ghi nhận hoàn thủ công**, nhập mã giao dịch ngân hàng; một người khác phải duyệt (4–64 ký tự chữ, số, `-_.`). Refund → `SUCCEEDED` (`provider_ref = MANUAL:<mã>`), intent → `REFUNDED` (nguồn `operator`), owner nhận `payment.refunded` một lần. Gọi lại là no-op.
  5. `409`: đã có refund khác đang sống cho intent này. Xem nó trước, không chuyển tiền hai lần.

### <a id="payment-late-success"></a>Tiền về muộn (`PaymentLateSuccessUnrefunded` P1 / `PaymentLateSuccessRefunds` P3)
- Owner (Commerce hoặc Subscription) tự hoàn bằng saga `payrefund.v1`. Quá 1 giờ chưa hoàn nghĩa là owner không xử lý: xem log `arrived after the … closed`, rồi hoàn tay như trên với `reason: LATE_PAYMENT`.
- Nếu P3 lặp lại nhiều lần thì deadline 20 phút quá ngắn so với tốc độ ngân hàng.

### <a id="payment-webhook-inbox"></a>Inbox webhook tồn đọng (`PaymentWebhookInboxLagging`)
- Webhook đúng chữ ký đã được ack nhưng chưa được xử lý. Kiểm `payment/outbox-relay` còn chạy không (`ServiceUnitDown`), rồi xem log `|= "inbox"`. Event không mất: chúng nằm trong `payment.provider_events`.

### <a id="paid-not-delivered"></a>Đã trả tiền nhưng chưa nhận (`TopupPaidNotCredited`, `InvoicePaidNotActivated`, P1)
- **Kiểm:** panel *Oldest in-flight saga by step*; `commerce.saga_steps` / `subscription.saga_steps` của instance đó, cột `last_error`.
- **Xử lý:**
  - Bước này retry mãi và không bao giờ bị bù trừ. Sửa dependency đang lỗi (ledger, Postgres, Payment).
  - Không cộng Coin hay áp invoice bằng tay, vì saga sẽ làm lại và cộng hai lần.
- **Đóng khi:** saga sang bước tiếp theo.

### <a id="saga"></a>Saga (`SagaFailed`, `SagaStepStuck`, `SagaCompensationsHigh`, `SagaInstancesFailedOpen`, `RefundInFlightTooLong`)
- `FAILED`: bù trừ lỗi quá 20 lần, **cần người**. Xem intent ở Payment, hoàn tiền tay nếu cần.
  - Với `packbuy.v1`: so `commerce.pack_orders` với `cosmetics.grants` (grant_key `order:{id}:…`).
- `STUCK`: bước không được bù trừ vẫn đang lỗi; nó retry mỗi tối đa 5 phút. Xem `last_error`.
- Compensations > 20 %: một dependency đang từ chối (thường là PSP hoặc Cosmetics).
- Chi tiết saga: `docs/architecture/slo.md` §6.

## Service

### <a id="service-down"></a>Service hoặc unit chết (`ServiceDown`, `ServiceUnitDown`)
- **Kiểm:**
  - `pnpm services:logs -- <service>` hoặc `tools/run-logs/<svc>.err*.log`: panic, port đã bị chiếm, migration lỗi, thiếu env.
  - Prometheus → Targets.
- **Xử lý:**
  - Local: `pnpm services:run`.
  - Caller đã tự hạ cấp qua breaker (`docs/architecture/slo.md` §4).
  - ServiceDown ẩn mọi alert khác của service đó.

### <a id="error-rate"></a>Tỉ lệ 5xx hoặc lỗi gRPC cao (`ServiceErrorRateHigh`, `GrpcErrorRateHigh`)
- Dashboard *Service golden signals* → *Errors by route and code*; chấm exemplar trên panel latency mở trace lỗi.
- Log `| severity_text="ERROR"`. Thường do một dependency (xem *Outbound calls* và *Circuit breakers*).

### <a id="latency"></a>Chậm (`ServiceLatencyHigh`, `KeyRouteSlow`)
- Mở exemplar ở p99. Span dài nhất cho biết nguyên nhân: transaction Postgres, gRPC authz hay Redis. Xem thêm [#postgres-connections](#postgres-connections).

### <a id="message-send"></a>Gửi tin lỗi hoặc chậm (`MessageSend*`)
- Breaker `messaging → community` mở nghĩa là Community authz lỗi. Messaging trả 503 theo thiết kế (fail closed).
- Nếu chỉ chậm: trace thường cho thấy thời gian nằm ở transaction ghi seq, tin nhắn và outbox.

### <a id="login"></a>Đăng nhập lỗi hoặc chậm (`LoginErrorBudgetFastBurn`, `LoginSlow`)
- Identity tự cấp token (GL-ADR-065). 5xx khi đăng nhập thường do Postgres của Identity (pool cạn, migration thiếu) hoặc khoá ký không đọc được (`AUTH_SIGNING_KEY_FILE`).
- Chậm: hash argon2id giới hạn 4 luồng song song; nhiều đăng nhập cùng lúc sẽ xếp hàng. Xem span `POST /auth/login`.
- Service khác trả 503 khi không lấy được JWKS của Identity (`/.well-known/jwks.json`): fail closed theo thiết kế.

### <a id="outbox"></a>Outbox (`OutboxLagging`, `OutboxStalled`, `OutboxDeadLetters`, `OutboxPublishFailing`)
- **Kiểm:**
  - `outbox_publish_failures_total` theo `event_type` cho biết loại sự kiện đang lỗi; nguyên nhân thường là Redis live hoặc SNS (LocalStack).
  - Relay còn sống không (`ServiceUnitDown`).
- **Xử lý:** sửa nguyên nhân trước, rồi phát lại trong Ops Center: Thanh toán hoặc Ví và cửa hàng → **Sự kiện kẹt** → **Gửi lại**.

### <a id="realtime-admission"></a>Realtime từ chối kết nối mới (`RealtimeAdmissionRejecting`, P3)
- **Ý nghĩa:** node Realtime nhận quá `WS_ADMISSION_RATE` (mặc định 500) kết nối mới mỗi giây. Handshake vượt mức được đóng với `4429 retry_after=N`. Ticket chưa bị tiêu nên client thử lại bằng chính ticket đó, sau ít nhất N giây cộng jitter. Người đang kết nối không bị ảnh hưởng.
- **Kiểm:**
  - `GET /internal/v1/stats` (header `X-Glitch-Internal-Key`, chỉ gọi thẳng cổng :8084, không qua Traefik): `connections`, `admission_rejected`, `max_queue_depth`, `draining`.
  - Có đợt reconnect hàng loạt không (deploy, Redis reconnect, mạng chập). Nếu có thì đây là hành vi đúng và sẽ tự hết.
  - Một client lỗi vòng lặp reconnect: tìm IP lặp lại trong access log của Traefik.
- **Xử lý:** nếu tải thật sự tăng thì thêm node, hoặc nâng `WS_ADMISSION_RATE` sau khi đo CPU và Community authz. Không tắt giới hạn.

### <a id="database-slow"></a>Truy vấn chậm (`DatabaseSlowQueries`)
- **Ý nghĩa:** một hàm repository (nhãn `op`) vượt `SLOW_QUERY_MS` (250 ms) hơn 6 lần mỗi phút. Bình thường mỗi lần đọc mất 1–5 ms.
- **Kiểm:** log `slow query` có `op`, `duration_ms`, `rows`, `request_id`. Xem `db_query_duration_seconds` theo `op`, rồi `pg_stat_statements` để lấy câu SQL (đã bỏ tham số). Chạy `EXPLAIN (ANALYZE, BUFFERS)` theo mẫu [tools/load/explain.sql](../../tools/load/explain.sql).
- **Xử lý:** nhiều `op` cùng chậm nghĩa là máy DB quá tải hoặc đang chờ khoá, không phải do một câu SQL. Một `op` chậm: xem plan, thống kê (`last_analyze`) và index đang có trước khi thêm index mới.

### <a id="database-pool"></a>Chờ kết nối DB (`DatabasePoolWaiting`)
- **Ý nghĩa:** request phải chờ trung bình hơn 100 ms mới có kết nối trong pool.
- **Kiểm:** `db_pool_acquired_conns` có bằng `db_pool_max_conns` không, và `op` nào chiếm nhiều thời gian nhất (`rate(db_query_duration_seconds_sum)`).
- **Xử lý:** sửa `op` chậm trước. Chỉ tăng `DB_MAX_CONNS` khi tổng pool của mọi tiến trình còn dưới `max_connections` (local 400); vượt mức đó thì **mọi** service lỗi `53300`.

### <a id="database-errors"></a>Lỗi DB (`DatabaseErrors`)
- **Kiểm nhãn `code`:** `53300` là hết kết nối (xem mục trên); `57014` là quá `DB_STATEMENT_TIMEOUT_MS`; `40001`/`40P01` là xung đột hoặc deadlock; `conn` là mất kết nối tới Postgres. `canceled` (người gọi bỏ đi) không báo động.
- Vi phạm UNIQUE/CHECK và "không có dòng" là kết quả bình thường nên không được đếm.

### <a id="overload"></a>Service từ chối request (`RequestsShed`)
- **Ý nghĩa:** tiến trình đang phục vụ quá `HTTP_MAX_INFLIGHT` request (mặc định 1000) nên trả `503` kèm `Retry-After` cho phần dư. Đây là cơ chế bảo vệ: request được nhận vẫn nhanh. Lời gọi `/internal/` được gấp đôi chỗ, health check luôn qua.
- **Kiểm:** `http_server_inflight_requests`, `DatabasePoolWaiting`, và lưu lượng theo route. Lưu lượng bình thường mà vẫn đầy nghĩa là phía sau đang chậm.
- **Xử lý:** lưu lượng thật thì thêm replica của service (API không giữ trạng thái). Không tăng `HTTP_MAX_INFLIGHT` khi pool đang phải chờ: làm vậy chỉ kéo dài hàng đợi. Xem [performance.md](performance.md).

### <a id="degradation"></a>Breaker mở (`CircuitOpen`)
- Ma trận hạ cấp: `docs/architecture/slo.md` §4. Breaker thử đóng lại sau 10 s. Sửa `target`, không sửa caller.

### <a id="search-indexing"></a>Search không cập nhật kịp (`SearchIndexerFailing`, `SearchChunkBacklogStale`, P3)
- **Ý nghĩa:** indexer không áp dụng được event tin nhắn (event nằm lại SQS để giao lại), hoặc hàng đợi chunk (`search.chunk_dirty_channels`) có kênh chờ quá 30 phút. Tìm kiếm và Ask trả kết quả cũ hoặc thiếu tin mới; không có gì sai quyền bị lộ vì ACL vẫn kiểm lúc truy vấn.
- **Kiểm:**
  - Elasticsearch có chạy không: `docker ps --filter name=glitch-elasticsearch`.
  - Ollama (embedding `bge-m3`) có chạy không: `curl -s http://127.0.0.1:11434/api/tags`.
  - Community/Messaging trả lời không (chunker đọc danh sách kênh và tin nhắn qua gRPC/REST nội bộ).
  - Log: `{service_name="search", service_instance_unit="indexer"} |= "event failed"` và `{service_name="search", service_instance_unit="chunker"} |= "chunk claim failed"`.
  - Kích thước và tuổi hàng đợi: metric `search_dirty_channels`, `search_dirty_oldest_seconds`.
- **Xử lý:** bật lại phụ thuộc bị chết; indexer nhận lại event từ SQS, chunker tự thử lại với backoff (tối đa vài phút mỗi kênh). Kênh của community đã xoá được chunker tự bỏ khỏi hàng đợi. Nếu chỉ mục lệch sau sự cố dài, chạy lại `pnpm search:backfill <communityId>`. Trong lúc `pnpm search:backfill-all` chạy bước semantic, hàng đợi luôn có khoảng 64 kênh: đó là bình thường.

### <a id="interpreter-translation"></a>Dịch lỗi nhiều (`InterpreterTranslationsFailing`, P3)
- **Ý nghĩa:** hơn 30 % lượt dịch (`kind=message` hoặc `caption`) kết thúc mà không có bản dịch. Người dùng thấy "chưa dịch được" và vẫn đọc được bản gốc. Không có bản dịch sai nào được hiển thị.
- **Kiểm:**
  - Ollama có chạy không: `curl http://127.0.0.1:11434/api/tags`.
  - GPU có đang bị việc khác chiếm không (WorldSeed dùng chung model `qwen2.5:latest`).
  - `ai_requests_total{task=~"interpreter.*", outcome}`: `timeout` hoặc `busy` nghĩa là hàng đợi đầy; `circuit_open` nghĩa là model chết.
  - Log `interpreter` có `suspect translation`: model trả sai ngôn ngữ hoặc làm theo nội dung tin nhắn. Bộ kiểm đã từ chối các bản đó.
- **Xử lý:**
  - Khởi động lại Ollama.
  - Giảm tải GPU: tạm dừng WorldSeed nếu owner đồng ý.
  - Tăng `queue_wait_s` / `timeout_s` trong `services/interpreter/config/ai-profiles.yaml` nếu chỉ chậm.
  - Tỉ lệ `suspect` cao kéo dài là vấn đề chất lượng model: ghi vào báo cáo eval, không nới bộ kiểm.

### <a id="interpreter-captions"></a>Phụ đề chậm hoặc mất (`InterpreterCaptionLagHigh`, `InterpreterSpeechDropped`, P3)
- **Ý nghĩa:**
  - Lag: từ lúc người nói dừng tới lúc phụ đề hiện, p95 vượt 5 s.
  - Drop: lời nói bị bỏ vì hàng đợi STT đầy (`QUEUE_FULL`) hoặc STT lỗi (`STT_ERROR`). Các khoảng ngắt vì consent (`EPOCH_STALE`) và im lặng (`NO_SPEECH`) là bình thường.
- **Kiểm:**
  - `speech_stt_seconds`: STT CPU cho 1 câu nên dưới 2–3 s với model `small`.
  - `speech_active_sessions`: số phòng một worker giữ.
  - Mức CPU của tiến trình `interpreter-worker`.
- **Xử lý:**
  - Giảm `WORKER_MAX_SESSIONS`, hoặc chạy thêm một worker. Lease có fence nên hai worker không giữ cùng một phiên.
  - Đổi `STT_DEVICE=cuda` nếu GPU rảnh.
  - Hạ `STT_MODEL` xuống `base` (nhanh hơn, kém chính xác hơn).
- Nhãn chỉ có `reason`/`kind`/`outcome`. Muốn biết phiên nào thì xem log worker theo `session_id`; log không chứa nội dung lời nói.

### <a id="voice-memory-analysis"></a>Ghi chú cuộc họp chậm hoặc thiếu (`VoiceMemoryWindowLagHigh`, `VoiceMemoryWindowsFailing`, `VoiceMemoryFinalizeSlow`, `VoiceMemoryEvidenceRejectedHigh`, P3)
- **Ý nghĩa:**
  - Lag: một cửa sổ 5 phút đã đóng nhưng sau hơn 3 phút (p95) vẫn chưa phân tích xong. Live notes, Catch me up và Ask thấy trạng thái cũ.
  - Failing: cửa sổ bị bỏ sau khi đã thử lại. Phần đó không có ghi chú và báo cáo thành `PARTIAL`, có ghi rõ khoảng trống.
  - Finalize: từ lúc cuộc họp kết thúc tới khi có báo cáo, p95 vượt 5 phút.
  - Evidence: model đề xuất mục mà bằng chứng không hợp lệ (segment không tồn tại, sai revision, nằm ngoài cửa sổ). Các mục này đã bị loại, không hiển thị. Nếu số lượng tăng đột ngột thì prompt hoặc model đã đổi hành vi.
- **Kiểm:**
  - `ai_requests_total{task=~"voice_memory.*", outcome}` theo provider: Meta lỗi `rate_limited`/`unavailable` thì chuỗi chuyển sang Ollama, chậm hơn nhiều.
  - Meta: key còn hạn không (`AI_ALLOW_PAID_PROVIDERS=true`, `META_API_KEY` trong `.env` của service; không in key ra). Ollama: `curl http://127.0.0.1:11434/api/tags`; GPU có đang bị WorldSeed chiếm không.
  - `voice_memory_windows_total{outcome}` và `voice_memory_evidence_validation_failures_total{reason}`.
  - `uv run --no-sync voice-memory-cli status <session_id>`: trạng thái từng cửa sổ, không in nội dung.
- **Xử lý:**
  - Meta lỗi kéo dài: kiểm hạn mức của key; tạm thời Ollama vẫn chạy được (chậm).
  - Tăng `timeout_s` trong `services/voice-memory/config/ai-profiles.yaml` nếu chỉ chậm.
  - Evidence bị loại nhiều sau khi đổi prompt: tăng `PROMPT_VERSION`, chạy lại replay (`voice-memory-cli replay`) với kịch bản mẫu và so kết quả. Không nới bộ kiểm bằng chứng.

### <a id="qa-answers"></a>Trợ lý Q&A không trả lời được (`QaAnswersFailing`, `QaBotMessagesFailing`, P3)
- **Ý nghĩa:**
  - Answers: câu hỏi bị bỏ sau 3 lần thử, do chuỗi model, Search hoặc Messaging lỗi. Các trường hợp im lặng có chủ đích (`no_evidence`, `low_confidence`, `no_citation`, `unanswerable`) là bình thường và không được tính.
  - Bot messages: Messaging từ chối (`rejected`: câu hỏi đã bị xoá hoặc ẩn) hoặc không nhận (`unavailable`) tin trả lời công khai của GLITCH Assistant. Khi Messaging không nhận, người hỏi vẫn có thẻ gợi ý riêng.
- **Kiểm:**
  - `qa_answers_total{outcome}` và `qa_dependency_errors_total{dependency}`, để biết lỗi nằm ở `llm`, `dependency` (Search, Messaging) hay `elasticsearch` (chỉ mất knowledge card, câu trả lời vẫn chạy).
  - `ai_requests_total{task=~"qa.*", outcome}` theo provider: Meta lỗi thì chuỗi chuyển sang Ollama, chậm hơn.
  - Search có sống không (`/health/ready` ở :8090); Messaging có sống không, và `MESSAGING_BOT_KEY` ở Messaging và Q&A có khớp không (không in key; chạy lại `pnpm services:env` để đồng bộ).
- **Xử lý:**
  - Sửa dependency; worker tự thử lại ở lần claim sau (lease 120 giây).
  - Cần tắt khẩn cấp: `QA_ENABLED=false` rồi khởi động lại `qa-worker`. API, thư viện tri thức và nút "Gỡ" vẫn hoạt động. Hoặc admin chuyển channel về `OFF`.
  - Không sửa tay bảng `qa.questions` để "đẩy" câu hỏi: trạng thái đi theo lease.

### <a id="qa-detector"></a>Bộ phát hiện câu hỏi bị treo (`QaDetectorStalled`, P3)
- **Ý nghĩa:** detector ghi lại thời điểm mỗi lần poll xong (mặc định 10 giây một lần). Hơn 5 phút không có lần nào trong khi worker vẫn sống. Câu hỏi mới không được phát hiện.
- **Kiểm:** log worker `|= "scan failed"`; Messaging `channels/last-seq` và `messages/range` có trả lời không; Postgres có sống không (`PostgresDown`).
- **Xử lý:** sửa Messaging hoặc Postgres rồi khởi động lại `qa-worker`. Cursor chỉ tiến lên và câu hỏi idempotent theo `message_id`, nên poll lại không tạo trùng. Khi channel bật lại sau thời gian tắt, detector bắt đầu từ tin mới nhất, không quét lại lịch sử.

### <a id="moderation-worker"></a>Kiểm duyệt tự động bị treo hoặc không thực hiện được (`ModerationWorkerStalled` P2, `ModerationActionsFailing` P3)
- **Ý nghĩa:** worker không xong lô nào và cũng không ghi được nhịp sống trong 5 phút; hoặc Community/Messaging không trả lời khi worker cần báo cáo hay ẩn tin. Tin nhắn vẫn gửi bình thường (kiểm duyệt không bao giờ chặn gửi) và thành viên vẫn báo cáo tay được.
- **Kiểm:**
  - Postgres có sống không (`PostgresDown`): nhịp sống là một câu đọc DB mỗi phút.
  - `moderation_dependency_errors_total{dependency}`: `community` hay `messaging`. Key `MESSAGING_MODERATION_KEY` ở hai bên có khớp không (không in key; `pnpm services:env` đồng bộ lại).
  - Dead letter: `glitch-local-moderation-dlq` ([#sqs-backlog](#sqs-backlog)).
- **Xử lý:** sửa dependency rồi khởi động lại `moderation-worker`. Phát lại là an toàn: mỗi phiên bản nội dung của một tin chỉ có một phát hiện.
- **Tắt khẩn cấp:** `MODERATION_ENABLED=false` rồi khởi động lại worker. Hàng chờ báo cáo và nút khiếu nại nằm ở Messaging nên vẫn chạy.

### <a id="moderation-ai"></a>Mô hình kiểm duyệt không trả lời (`ModerationAiUnavailable`, P3)
- **Ý nghĩa:** `CLASSIFIER` cần embedding `bge-m3`, `MODEL` cần mô hình chấm; cả hai chạy bằng Ollama trên máy. Khi một tầng không trả lời, kết quả của các tầng trước vẫn có hiệu lực và **không tin nào bị ẩn chỉ vì thiếu ý kiến thứ hai** (chỉ đánh dấu để người xem).
- **Kiểm:** `curl http://127.0.0.1:11434/api/ps`; bộ nhớ GPU có đủ cho cả hai mô hình không; log worker `|= "skipped"`.
- **Xử lý:** khởi động lại Ollama, rồi worker (worker nạp sẵn mô hình chấm khi khởi động). Tin đã bỏ qua không được chấm lại.

### <a id="moderation-quality"></a>Kiểm duyệt viên bác nhiều phát hiện (`ModerationOverturnedHigh`, P3)
- **Ý nghĩa:** trong 24 giờ, hơn một nửa phát hiện của một tầng bị kiểm duyệt viên bác. `RULE`: danh sách từ hoặc link của một cộng đồng quá rộng. `CLASSIFIER`/`MODEL`: mô hình nhầm.
- **Kiểm:** bảng "Phát hiện gần đây" trong phần cài đặt của cộng đồng đó; dashboard Service, hàng *AI Moderation*.
- **Xử lý:** với `RULE`, chủ cộng đồng sửa danh sách. Với mô hình: thêm trường hợp nhầm vào `services/moderation/eval/hard_cases.jsonl`, huấn luyện lại và so với `report.json` cũ trước khi thay. Trong lúc chờ, cộng đồng chuyển về chế độ chỉ đánh dấu.

### <a id="notification-push"></a>Push mobile lỗi hoặc treo (`NotificationPushFailing`, `NotificationPushStalled`, P3)
- **Ý nghĩa:**
  - Failing: hơn 20% lần gửi trong 15 phút bị Expo từ chối hoặc lỗi mạng (`result` là `retry` hoặc `failed`). `skipped` (người dùng đã đọc trước khi push đi) và `device_gone` (app đã gỡ, thiết bị bị tắt) là bình thường.
  - Stalled: dispatcher không xong vòng nào trong 5 phút dù worker vẫn sống, thường do Postgres.
  - Inbox trong app vẫn đủ; chỉ thông báo trên điện thoại bị trễ hoặc mất. Nội dung push luôn là câu chung, không có nội dung tin nhắn.
- **Kiểm:**
  - log worker `|= "notification push"`: mã lỗi Expo đã được giới hạn (`MessageRateExceeded`, `InvalidCredentials`, HTTP status), không có token hay nội dung;
  - `InvalidCredentials` nghĩa là FCM key trên tài khoản Expo sai hoặc hết hạn, hoặc `EXPO_PUSH_ACCESS_TOKEN` sai;
  - `notification_push_queue_pending` tăng dần: hàng đợi đang dồn;
  - Postgres có sống không (`PostgresDown`).
- **Xử lý:** sửa key hoặc mạng rồi để dispatcher tự thử lại (backoff 30 giây, 2 phút, 10 phút, 1 giờ; tối đa 5 lần rồi `FAILED`). Không sửa tay `notification.notification_deliveries` hay `notification.push_devices`. Tắt khẩn cấp: `NOTIFICATION_PUSH_ENABLED=false` rồi khởi động lại worker; delivery vẫn được xếp hàng và gửi khi bật lại (bản đã đọc thì bị bỏ qua).

### <a id="catchup-digests"></a>Catch-up không dùng được model (`CatchupDigestsDegraded`, P3)
- **Ý nghĩa:** hơn một nửa số digest trong một giờ được dựng bằng bản dự phòng: xếp hạng bằng code, không có đoạn tóm tắt do model viết, vì chuỗi model lỗi. Digest yên lặng (dưới 15 tin chưa đọc) và digest lấy từ cache không được tính. Người dùng vẫn thấy các điểm chính, kèm link tới tin gốc.
- **Kiểm:**
  - `ai_requests_total{task=~"catchup.*", outcome}` theo provider: Meta lỗi thì chuỗi chuyển sang Ollama;
  - Ollama có sống không (`:11434`);
  - `catchup_segments_total{outcome="failed"}`: tóm tắt segment cũng lỗi thì digest chỉ còn các segment đã có trong cache;
  - `catchup_dependency_errors_total{dependency}` (messaging, community).
- **Xử lý:** sửa provider (hạn mức key Meta, hoặc model Ollama chưa pull). Nếu chỉ chậm thì tăng `timeout_s` trong `services/catchup/config/ai-profiles.yaml`. Không cần dọn gì: digest dự phòng hết hạn theo TTL, và lần mở sau sẽ dựng lại bằng model.

### <a id="catchup-worker"></a>Worker Catch-up treo hoặc lỗi (`CatchupWarmerStalled`, `CatchupDailyFailing`, `CatchupOutboxStuck`, P3)
- **Ý nghĩa:**
  - Warmer: không xong lượt nào trong 10 phút, dù worker vẫn sống. Warmer vẫn ghi dấu thời gian khi `CATCHUP_ENABLED=false`, nên tắt bằng kill switch không làm alert này kêu.
  - Daily: bản tin hằng ngày bị bỏ sau 3 lần thử. `SKIPPED` (không có gì đáng đọc) là bình thường.
  - Outbox: `catchup.digest_ready` nằm trong outbox hơn 30 phút. Người dùng không nhận thông báo, nhưng trang daily digest vẫn hiển thị bản tin.
- **Kiểm:**
  - log worker `| severity_text=~"WARN|ERROR"`, `|= "daily digest failed"` hoặc `|= "outbox"`;
  - Community gRPC (:9082) và Messaging (`/internal/v1/users/{uid}/read-states`, `messages/range`) có trả lời không;
  - Postgres có sống không (`PostgresDown`);
  - LocalStack SNS (`:4566`) và `SNS_TOPIC_ARN` trong env của catchup.
- **Xử lý:** sửa dependency rồi khởi động lại `catchup-worker`. Run daily dùng lease 5 phút nên tự được nhận lại; outbox tự thử lại với backoff. Không sửa tay `catchup.daily_runs` hoặc `catchup.outbox`. Muốn tắt khẩn cấp: đặt `CATCHUP_ENABLED=false` rồi khởi động lại worker; API on-demand vẫn chạy.

### <a id="lens-purge"></a>Lens chưa xoá nguồn đã gỡ (`LensPurgeOverdue`, `LensPurgeStalled`, P2)
- **Ý nghĩa:** Q3 của GL-ADR-066 hứa: nguồn bị gỡ (unbind, tắt Lens, tắt AI, mất quyền GitHub) ngừng phục vụ ngay và bị xoá trong 5 phút. Ask đã lọc nguồn này nên người dùng không thấy nữa, nhưng chunk và artifact vẫn nằm trong `lens.*` hoặc index `glitch-lens-chunks`. Đây là lời hứa về quyền riêng tư nên xử lý trong ngày. `LensPurgeStalled` nghĩa là chính vòng purge không chạy, nên gauge tuổi cũng đứng yên.
- **Kiểm:**
  - log worker `|= "purge"`; đếm `state = 'REMOVING'` trong `lens.sources` bằng một truy vấn chỉ đọc;
  - Postgres có sống không (`PostgresDown`);
  - outbox có kẹt không (`LensOutboxStuck`): `lens.source.removed` không phát thì Search không xoá chunk khỏi Elasticsearch.
- **Xử lý:** sửa nguyên nhân rồi khởi động lại `lens-worker`; purge tự chạy lại ở lượt sau và idempotent. Không xoá tay bằng SQL hoặc gọi thẳng Elasticsearch: purge ghi `lens.source.removed` vào outbox trong cùng transaction, và Search dựa vào sự kiện đó để xoá chunk. Kill switch `LENS_ENABLED=false` không dừng purge.

### <a id="lens-ingest"></a>Lens không nạp được nguồn (`LensParserFailing`, `LensSyncFailing`, `LensOutboxStuck`, `SearchLensIndexerFailing`, P3)
- **Ý nghĩa:**
  - Parser: tiến trình con parse file bị timeout (`LENS_PARSE_TIMEOUT_S`) hoặc crash. File bị từ chối vì chính nó (`too_large`, `encrypted`, `unsupported_*`) không được tính.
  - Sync: lượt đồng bộ GitHub hoặc URL lỗi (GitHub/trang đích không trả lời, lỗi bất ngờ). Chờ ngân sách (`budget`), bị thu hồi (`revoked`) và URL bị chặn (`rejected`) là kết quả bình thường.
  - Outbox: sự kiện `lens.*` nằm trong outbox hơn 30 phút. Search không index chunk mới và không xoá chunk đã gỡ; Ask vẫn lọc nguồn đã gỡ.
  - Search lens indexer: sự kiện `lens.*` đã tới queue `glitch-local-lens` nhưng Search không áp dụng được (Lens API chunks không trả lời, Elasticsearch lỗi). Log `{service_name="search", service_instance_unit="lens-indexer"}`.
- **Kiểm:**
  - log worker `|= "parse"`, `|= "sync"` hoặc `|= "outbox"`; `lens_dependency_errors_total{dependency}` (github, messaging_or_community);
  - GitHub: `https://www.githubstatus.com`; GitHub App còn được cài không; `LENS_GITHUB_*` trong env của lens (không in giá trị);
  - LocalStack SNS (`:4566`), `SNS_TOPIC_ARN`, và queue `glitch-local-lens` cho Search;
  - parser: `lens_parse_duration_seconds` theo `format`; RAM máy (OCR tốn bộ nhớ).
- **Xử lý:** sửa dependency rồi khởi động lại `lens-worker`; job và outbox tự thử lại với backoff. Parser timeout lặp lại với một định dạng: tăng `LENS_PARSE_TIMEOUT_S` hoặc tắt OCR extra. Muốn tắt khẩn cấp phần nạp: `LENS_ENABLED=false` rồi khởi động lại worker; API và purge vẫn chạy.

### <a id="lens-backlog"></a>Lens chậm nạp hoặc vòng worker đứng (`LensDiscoveryLagging`, `LensParseBacklog`, `LensWorkerLoopStalled`, `LensEventsFailing`, `LensBudgetExhausted`, P3)
- **Ý nghĩa:**
  - Discovery: kênh Lens quá hạn quét file đính kèm hơn 10 phút. Có consumer sự kiện (S1) thì kênh có file mới được quét ngay, nên lag tăng nghĩa là discovery không theo kịp hoặc đang lỗi (Messaging hoặc Community không trả lời; kênh lỗi được thử lại sau 60 giây).
  - Parse: job parse chạy được cũ nhất đã chờ hơn 30 phút. Job chờ ngân sách bị hoãn sang kỳ sau nên không tính.
  - Vòng `discovery`, `parse` hoặc `sync` không xong lượt nào trong 15 phút khi worker vẫn sống, tức vòng bị treo.
  - Sự kiện: consumer `events` không áp dụng được lô sự kiện. SQS giao lại, sau `maxReceiveCount` thì vào DLQ. Trong lúc đó file mới chờ lượt đối soát 15 phút, và file của tin nhắn đã xoá vẫn phục vụ tới lượt recheck hằng giờ.
  - Ngân sách: một hạn mức cứng (`lens.ask`, `lens.ocr`, `lens.parse`, `lens.sync`) từ chối hơn 20 lần trong một giờ.
- **Kiểm:**
  - dashboard *GLITCH services*, hàng *Lens (AI-9)*: discovery lag, oldest job, tuổi vòng worker, sự kiện theo `event_type`/`outcome`;
  - log worker `|= "discovery"`, `|= "parse"`; `lens_dependency_errors_total{dependency}`;
  - queue `glitch-local-lens-ingest` (LocalStack `:4566`) và DLQ của nó: chỉ đọc số lượng, không move hay xoá message trong DLQ;
  - `SQS_LENS_INGEST_QUEUE_URL` trong env của lens có được đặt không (không in giá trị khác); thiếu thì worker log cảnh báo và discovery quét mọi kênh mỗi phút;
  - ngân sách: `lens_budget_refusals_total{workload}`; cộng đồng nào chạm hạn mức xem bằng truy vấn chỉ đọc `lens.jobs` có `state = 'DEFERRED'` và `error_code` ngân sách.
- **Xử lý:**
  - sửa dependency rồi khởi động lại `lens-worker`; việc nào cũng idempotent nên chạy lại an toàn;
  - vòng treo: khởi động lại `lens-worker` và giữ log để tìm bước bị treo;
  - backlog parse kéo dài vì máy yếu: chạy thêm một `lens-worker --role=parse` (job lease bằng `SKIP LOCKED`);
  - ngân sách: chỉ owner quyết định tăng hạn mức qua env `LENS_BUDGET_*`. On-call không tự nâng.

### <a id="lens-retention"></a>Lens không xoá dữ liệu hết hạn (`LensRetentionStalled`, P3)
- **Ý nghĩa:** vòng `cleanup` của `lens-worker --role=janitor` chạy mỗi giờ. Nó xoá câu hỏi Quick Ask quá 7 ngày (lịch sử chỉ người hỏi thấy), dòng audit quá 30 ngày (migration 00007), job và outbox cũ. Hơn 2 giờ không xong lượt nào khi worker vẫn sống nghĩa là Lens đang giữ dữ liệu quá hạn đã hứa.
- **Kiểm:**
  - log worker `|= "cleanup step failed"` (có stack trace);
  - Postgres của Lens có sống không, role của Lens có quyền DELETE trên `lens.asks` và `lens.audit_events` không;
  - `lens_audit_events_expired_total` trên dashboard *GLITCH services*, panel audit của Lens;
  - đếm chỉ đọc: `SELECT count(*) FROM lens.asks WHERE expires_at < now()` và `SELECT count(*) FROM lens.audit_events WHERE at < now() - interval '30 days'`.
- **Xử lý:**
  - sửa lỗi rồi khởi động lại `lens-worker`; lượt đầu chạy ngay khi khởi động và xoá dần theo lô 5000 dòng audit;
  - không xoá tay bằng SQL và không tắt trigger của `lens.audit_events`: trigger chỉ cho xoá dòng đã quá 30 ngày, và đó là chủ ý.

### <a id="lens-ask"></a>Lens Ask lỗi hoặc chậm (`LensAskModelUnavailable`, `LensAskErrorBudgetFastBurn` P2, `LensAskErrorBudgetSlowBurn`, `LensAskSlow`, P3)
- **Ý nghĩa:** hơn 30% câu trả lời Lens trong 30 phút kết thúc bằng `model_unavailable` vì cả chuỗi profile lỗi. Kênh riêng tư chỉ dùng `lens.ask.local` (Ollama), nên Ollama chết là đủ làm alert này kêu.
- **Kiểm:** `ai_requests_total{task=~"lens.ask.*", outcome}` theo provider; Ollama có sống không (`:11434`) và đã pull model trong `services/lens/config/ai-profiles.yaml` chưa; hạn mức key Meta (profile `lens.ask`).
- **SLO (`lens-ask-availability`, 99 %):** câu hỏi lỗi là route trả 5xx (Search, Community hoặc model chết trước khi stream) hoặc stream kết thúc `FAILED`. 4xx (không có quyền, Lens tắt, rate limit, hết ngân sách) và từ chối trả lời vì thiếu bằng chứng không tính là lỗi. Fast burn: xem `lens_dependency_errors_total{dependency}` và trace có `error=true` để biết phụ thuộc nào hỏng. `LensAskSlow`: p95 thời gian trả lời (chỉ khi có model trả lời) quá 20 giây; thường do Ollama chạy CPU hoặc GPU bận việc khác.
- **Xử lý:** sửa provider. Không bật `cloud_for_private` để "chữa cháy": đó là quyết định của người quản lý kênh (Q4), không phải của on-call.

### <a id="lens-hybrid"></a>Lens tìm bằng vector bị suy giảm (`SearchLensHybridDegraded`, `SearchLensVectorsBacklog`, P3)
- **Ý nghĩa:** GL-ADR-067. Lens tìm nguồn bằng BM25 cùng kNN trên vector `bge-m3`.
  - `SearchLensHybridDegraded`: quá nửa lượt tìm trong 15 phút chỉ dùng BM25, vì không embed được câu hỏi hoặc truy vấn kNN lỗi.
  - `SearchLensVectorsBacklog`: hơn 500 chunk đã vào index nhưng chưa có vector, do embedder chết lúc index, và vòng backfill chưa đuổi kịp.
  - Cả hai trường hợp Lens vẫn trả lời. Chỉ là tìm kém hơn với câu hỏi diễn đạt khác hoặc hỏi tiếng Việt trên tài liệu tiếng Anh.
- **Kiểm:**
  - Ollama có sống không (`:11434`) và đã pull `bge-m3` chưa;
  - `search_lens_retrieval_total{mode}` và `search_lens_vectors_total{outcome}` (`deferred` tăng nghĩa là embed lỗi lúc index; `failed` nghĩa là backfill lỗi);
  - log `search` có `lens knn failed` (lỗi Elasticsearch, ví dụ trường vector chưa có trong mapping thì chạy lại `search-cli es-init`);
  - breaker của embedder (`ai_requests_total{task=~"embed.*"}`).
- **Xử lý:**
  - Sửa Ollama hoặc Elasticsearch. Backfill tự chạy lại mỗi phút, không cần làm tay.
  - Nếu vector gây lỗi kéo dài, tắt hybrid bằng `LENS_HYBRID=off` cho `search` và `search-lens-indexer` rồi khởi động lại. Lens trở về BM25, không mất dữ liệu.
  - Không xoá index hay xoá trường vector để "chữa cháy".

### <a id="voice-memory-capture"></a>Mất lời nói trong cuộc họp (`VoiceMemorySpeechDropped`, P3)
- **Ý nghĩa:** lời nói bị bỏ vì hàng đợi STT đầy (`QUEUE_FULL`) hoặc STT lỗi (`STT_ERROR`). Khoảng `CONSENT_PENDING` (chờ đồng ý) là bình thường. Metric `speech_*` dùng chung tên với AI-10, nên alert lọc theo `job="voice-memory"`.
- **Kiểm:** `speech_stt_seconds{job="voice-memory"}`; STT Meta lỗi thì chuyển sang Whisper local (CPU, chậm); `speech_active_sessions` theo worker.
- **Xử lý:** giảm `WORKER_MAX_SESSIONS` hoặc chạy thêm worker (lease có fence); kiểm key Meta; nếu một kênh bật cả phụ đề AI-10 lẫn ghi chú AI-11 thì STT chạy hai lần (giới hạn V1).

### <a id="voice-memory-purge"></a>Xoá cuộc họp lỗi (`VoiceMemoryPurgeFailing`, P2)
- **Ý nghĩa:** một cuộc họp đã bị yêu cầu xoá nhưng transcript, ghi chú và artifact vẫn còn trong DB. Đây là lời hứa về quyền riêng tư nên xử lý trong ngày.
- **Kiểm:** log worker `|= "purge"` theo `session_id`; Postgres có sống không (`PostgresDown`); phiên có đang ở `DELETING` không (`voice-memory-cli status`).
- **Xử lý:** sửa nguyên nhân (DB, quyền role `voice_memory_app`); worker tự thử lại ở lần claim sau. Không xoá tay bằng SQL: purge đi theo fence để không đua với worker khác.

### <a id="voice-memory-outbox"></a>Sự kiện Voice Memory không được phát (`VoiceMemoryOutboxStuck`, P3)
- **Ý nghĩa:** `voice_memory.report.ready` hoặc `voice_memory.action_item.confirmed` nằm trong outbox hơn 30 phút. Người tham gia và người được giao việc không nhận thông báo; ghi chú vẫn đọc được.
- **Kiểm:** LocalStack có chạy không (`docker ps --filter name=glitch-localstack`); topic SNS có tồn tại không; log worker `|= "outbox"` có `publish failed`.
- **Xử lý:** khởi động lại LocalStack; relay tự phát lại. Publisher chỉ cho phép endpoint LocalStack, nên lỗi cấu hình endpoint sẽ làm relay từ chối chứ không gửi ra AWS thật.

### <a id="voice-memory-tts"></a>Đọc tóm tắt bằng giọng server lỗi (`VoiceMemoryTtsFailing`, P3)
- **Ý nghĩa:** endpoint `POST /v1/meetings/{id}/briefing/audio` liên tục trả `tts_unavailable` hoặc lỗi. Web tự chuyển sang giọng của trình duyệt, nên tính năng vẫn dùng được nhưng chất lượng giọng phụ thuộc máy người dùng.
- **Kiểm:** file giọng Piper có ở `TTS_VOICES_DIR` không (mặc định `%USERPROFILE%\.glitch\piper`, cần `<voice>.onnx` và `<voice>.onnx.json`); `uv run --frozen python -c "import piper"` trong workspace; log API `|= "briefing"`; cờ `VOICE_MEMORY_TTS_ENABLED`.
- **Xử lý:** tải lại giọng `vi_VN-vais1000-medium` / `en_US-lessac-medium` từ `rhasspy/piper-voices` vào thư mục trên rồi khởi động lại API (giọng được nạp lười ở lần dùng đầu). Muốn tắt hẳn thì đặt `VOICE_MEMORY_TTS_ENABLED=false`; web vẫn dùng giọng trình duyệt.

## Hạ tầng

### <a id="postgres-down"></a>PostgreSQL chết (`PostgresDown`, P0)
- `docker ps --filter name=glitch-postgres`, rồi `docker logs glitch-postgres --since 10m`: disk đầy, OOM hoặc crash.
- `docker start glitch-postgres`. **Không bao giờ** `docker compose down -v` hay xoá volume `postgres_data`.
- Alert này ẩn các alert hệ quả của các kênh services, payment và media.

### <a id="postgres-connections"></a>Gần hết connection (`PostgresConnectionsHigh`)
- `SELECT application_name, state, count(*) FROM pg_stat_activity GROUP BY 1, 2 ORDER BY 3 DESC;` cho biết service nào giữ nhiều connection. Tìm transaction treo (`idle in transaction`); xem lại pool size của service đó.

### <a id="postgres-deadlocks"></a>Deadlock (`PostgresDeadlocks`)
- Log của Postgres có hai câu lệnh trong cuộc deadlock. Sửa thứ tự khoá (`FOR UPDATE` theo cùng một thứ tự id) trong service owner.

### <a id="redis-down"></a>Redis chết (`RedisDown`)
- `docker start glitch-redis` hoặc `glitch-redis-live`.
- Redis không phải nguồn sự thật: leaderboard đọc Postgres và presence tự dựng lại. Rate limit fail closed trong lúc này.

### <a id="redis-memory"></a>Redis gần đầy hoặc evict (`RedisMemoryHigh`, `RedisEvictions`)
- `redis-cli --bigkeys`; xem TTL của cache. Tăng `maxmemory` hoặc giảm TTL.

### <a id="localstack"></a>LocalStack chết (`LocalStackDown`, P1)
- `docker ps --filter name=glitch-localstack`, rồi `docker logs glitch-localstack --since 10m`.
- `docker start glitch-localstack`. Sau khi khởi động lại, kiểm topic và queue còn đủ không (`PERSISTENCE=1` giữ trạng thái). LocalStack không còn chạy S3; object nằm trên S3 thật. Bootstrap `ready.d` tự tạo lại topic, queue, DLQ và filter.
- Outbox của các service giữ event trong lúc này và tự phát lại khi LocalStack trở lại. **Không** xoá volume `localstack_data`.

### <a id="sqs-backlog"></a>Hàng đợi SQS tồn đọng hoặc có dead letter (`SqsQueueBacklog`, `SqsDeadLetters`)
- **Ý nghĩa:** `SqsQueueBacklog`: queue chính không lúc nào về dưới 100 message trong 15 phút, tức consumer của nó chết hoặc không theo kịp. `SqsDeadLetters`: message đã bị giao 5 lần mà consumer vẫn lỗi, nên SQS chuyển sang `<queue>-dlq`; nó **không** tự được xử lý lại.
- **Consumer của từng queue:** `glitch-local-notification` → notification-worker; `-identity`, `-messaging`, `-community`, `-subscription` → worker của service đó; `-community-discovery` → community-worker; `-search` → search-indexer; `-moderation` → moderation-worker. `realtime` không có consumer SQS nên không có alert backlog.
- **Kiểm:** consumer có chạy không (`pnpm services:logs`, alert `ServiceUnitDown`); log của consumer quanh lúc lỗi (`|= "sqs"`, `|= "event failed"`); xem nội dung message trong DLQ bằng lệnh đọc (không xoá): `docker exec glitch-localstack awslocal sqs receive-message --queue-url <dlq-url> --visibility-timeout 0 --max-number-of-messages 10`.
- **Xử lý:** sửa nguyên nhân trong consumer trước. Sau đó owner quyết định phát lại (`awslocal sqs start-message-move-task --source-arn <dlq-arn>`) hay bỏ. Các consumer đều idempotent theo `event_id`, nên phát lại an toàn. Agent không tự chạy lệnh di chuyển hay xoá message.

### <a id="elasticsearch"></a>Elasticsearch chết, đỏ hoặc gần hết heap (`ElasticsearchDown`, `ElasticsearchClusterRed`, `ElasticsearchHeapHigh`)
- Chỉ chạy với profile `ai`: `docker compose --profile ai up -d elasticsearch elasticsearch-exporter`.
- `docker logs glitch-elasticsearch --since 10m`: OOM, đĩa đầy, shard không gán được. `curl -s -u elastic:<mật khẩu> http://127.0.0.1:9200/_cluster/allocation/explain` cho biết shard nào và vì sao (không in mật khẩu ra log).
- Heap: tăng `ES_JAVA_OPTS` trong `deploy/docker/.env` (mặc định 1 GB) nếu máy còn RAM.
- Khi ES trở lại, indexer nhận lại event còn trên SQS; nếu chỉ mục bị mất thì chạy `pnpm search:backfill <communityId>`. **Không** xoá volume `es_data` khi chưa hỏi owner.

### <a id="edge-errors"></a>Lỗi ở edge (`EdgeErrorRateHigh`, `TraefikConfigReloadFailed`)
- 5xx tại Traefik mà service không thấy thì backend không tới được (port sai, service chết).
- Config lỗi: `docker logs glitch-traefik`. Trên Windows, file provider không tự reload, cần `docker restart glitch-traefik`.

## Media

### <a id="livekit-down"></a>LiveKit chết (`LiveKitDown`)
- `docker logs glitch-livekit --since 10m`, rồi `docker start glitch-livekit`. Phòng đang chạy sẽ rớt và client tự kết nối lại.

### <a id="media-quality"></a>Chất lượng media kém (`MediaRetransmitRatioHigh`, `MediaPacketsDropped`, `MediaQualityPoor`)
- Drop ở node nghĩa là SFU quá tải (CPU hoặc `mem_limit`): giảm số phòng hoặc tăng tài nguyên.
- Retransmit cao mà không drop thì vấn đề nằm ở mạng của người dùng; theo dõi tiếp, vì phía viewer (getStats) là PLANNED.

### <a id="media-client-quality"></a>Người nghe/xem nhận media kém (`ClientPacketLossHigh`, `ClientRTTHigh`)
- Số liệu này đến từ trình duyệt (getStats, mỗi 10 s, gửi 30 s một lần về Media). Đây là thứ người dùng thật sự nhận được.
- **Kiểm:** panel *Client packet loss p90* theo `context` (voice hoặc live) và `kind`.
  - Nếu cùng lúc có `MediaRetransmitRatioHigh` hoặc `MediaPacketsDropped`: SFU là nguyên nhân. Xem [#media-quality](#media-quality).
  - Nếu SFU khoẻ mà client vẫn mất gói hoặc RTT cao: mạng của người dùng, hoặc đường tới SFU (TURN, NAT, Wi-Fi).
- **Xử lý:**
  - Local: kiểm `livekit.yaml` (`rtc.use_external_ip`, dải UDP), và xem có service nào đang chiếm băng thông không.
  - Thật: bật hoặc kiểm TURN/TLS 443, và simulcast/dynacast để giảm bitrate cho người mạng yếu.
- Nhãn không chứa người dùng hay phòng: muốn biết ai bị ảnh hưởng thì xem log phía client (PLANNED), không tìm trong metric.

### <a id="broadcast-join"></a>Không vào xem được live (`BroadcastJoinFailing`)
- Trace của `POST /v1/broadcasts/{id}/ticket|playback`; thường do Broadcast → LiveKit (token) hoặc Redis live.

## Bảo mật

### <a id="internal-auth-rejected"></a>Gọi nội bộ sai key (`InternalAuthRejected`)
- Sau khi xoay key: so `INTERNAL_KEY` của caller với server; chạy lại `dev-env-init.ps1`.
- Nếu không đổi gì: có process lạ trên mạng nội bộ. Tìm `peer` trong log của server.

### <a id="auth-rejections"></a>401/403 tăng vọt (`AuthRejectionsSpike`)
- Nếu là bug: issuer, client id hoặc JWKS sai sau một lần deploy; người dùng thật bị khoá ngoài.
- Nếu là tấn công: đã bị từ chối. Xem phân bố theo route.

### <a id="login-failures"></a>Đăng nhập sai hàng loạt (`LoginFailuresSpike`)
- Có thể là credential stuffing. Identity khoá theo nguồn (IP): một IP sai 10 lần trong 15 phút thì bị khoá 15 phút với tài khoản đó; 50 lần sai thì chỉ những IP đã sai mới bị chặn, IP mới vẫn được thử một lần, nên chủ tài khoản không bị khoá oan (`identity_auth_logins_total{result="locked"}`). Rate limit ở edge theo IP; không log email.

### <a id="refresh-reuse"></a>Refresh token bị dùng lại (`RefreshTokenReuse`)
- **Ý nghĩa:** một refresh token đã xoay vòng được gửi lại sau 30 giây ân hạn. Identity đã thu hồi cả family (người dùng đó phải đăng nhập lại).
- **Kiểm:** nhiều family khác nhau cùng lúc nghĩa là cookie bị lộ hàng loạt hoặc BFF có bug gửi token cũ (ví dụ hai tab refresh song song quá 30 giây). Một tài khoản lặp lại: có thể bị chiếm session.
- **Xử lý:** bug BFF thì sửa client; nghi bị đánh cắp thì đặt lại mật khẩu (thu hồi mọi session). Không bao giờ log token.

### <a id="auth-email"></a>Gửi mã email lỗi (`AuthEmailSendFailing`)
- Dev: Mailpit (`docker ps --filter name=mailpit`, UI http://localhost:8025). Nếu dùng Resend: kiểm key và quota.
- Người dùng chưa xác minh có thể bấm "Gửi lại mã" sau khi mail chạy lại.

### <a id="ops-login-failures"></a>Đăng nhập staff sai nhiều (`OpsStaffLoginFailures`, P3)
- **Ý nghĩa:** mật khẩu hoặc mã MFA của staff sai nhiều lần ở `POST /ops/auth/*` (GL-ADR-068). Identity khoá một tài khoản staff 15 phút sau 5 lần sai.
- **Kiểm:** `identity.ops_audit` có các dòng `action='identity.staff.login'` với `outcome='FAILED'` và `details.step` (`password`, `totp`, `recovery`). Nếu chỉ một `actor_id` thì hỏi người đó; nhiều tài khoản cùng lúc là có người dò.
- **Xử lý:** route `/ops/auth/*` chỉ mở cho ops BFF (`OPS_BFF_KEY`) và bị chặn ở edge. Nếu nghi lộ mật khẩu: PLATFORM_ADMIN đình chỉ staff đó (mọi phiên bị thu hồi), rồi reset MFA. Không bao giờ log mật khẩu, mã hay ticket.

### <a id="ops-introspection"></a>Không introspect được phiên ops (`OpsIntrospectionUnavailable`, P2)
- **Ý nghĩa:** một service gọi `POST /internal/v1/ops/introspect` của Identity thất bại. Service đó fail closed: mọi thao tác ghi của operator trả 503, thao tác đọc vẫn chạy.
- **Kiểm:** Identity có chạy không (`ServiceDown`)? `AUTH_OPS_ISSUER` có được đặt trên Identity không (route trả `503 ops_disabled` khi chưa bật)? Internal key của service có khớp `IDENTITY_INTERNAL_API_KEY` không (401)?
- **Xử lý:** sửa nguyên nhân; không có cách bỏ qua introspection. Thao tác ghi của operator chạy lại khi Identity trả lời, cùng `Idempotency-Key`.

### <a id="ops-audit-retention"></a>Retention audit ops không chạy (`OpsAuditRetentionStalled`, P3)
- **Ý nghĩa:** vòng xoá dòng `identity.ops_audit` quá 365 ngày không chạy trong 2 giờ. Trigger vẫn chặn xoá dòng mới hơn, nên không mất gì; chỉ là dữ liệu cũ nằm lâu hơn hạn.
- **Kiểm:** log `ops audit retention` của Identity; vòng này chạy trong tiến trình API mỗi giờ.
- **Xử lý:** sửa lỗi DB rồi khởi động lại Identity. Không xoá tay và không tắt trigger.

### <a id="ops-approvals"></a>Phê duyệt ops chờ lâu hoặc kẹt (`OpsApprovalsStale` P3, `OpsApprovalExecutionStuck` P2, `OpsApprovalReconcilerStalled` P3)
- **`OpsApprovalsStale`:** có yêu cầu bốn mắt chờ quá 12 giờ và sẽ hết hạn ở giờ thứ 24. Nhắc một người có quyền `approved_by` của domain trong nhãn vào duyệt hoặc từ chối. Người xin và người bị tác động không tự duyệt được.
- **`OpsApprovalExecutionStuck`:** một phê duyệt ở `EXECUTING` quá 10 phút và reconciler không biết thao tác đã chạy hay chưa. Xem cột `executing_service` và `id` trong `identity.ops_approvals` (chỉ đọc), rồi tìm dòng audit có `approval_id` đó ở service thực thi. **Không** xin duyệt lại trước khi biết kết quả, vì có thể chạy hai lần. Reconciler chưa hỏi được Payment và Commerce (Phase 2), nên hiện chỉ tự giải quyết được thao tác của Identity.
- **`OpsApprovalReconcilerStalled`:** vòng mỗi phút trong tiến trình API của Identity không chạy. Xem log `ops approvals reconcile`; thường là lỗi DB. Phê duyệt hết hạn vẫn bị từ chối khi dùng, nên không hở quyền.
- **Đóng khi:** không còn `EXECUTING` quá hạn và `ops_approvals_reconcile_last_run_timestamp_seconds` tăng mỗi phút. Không sửa trạng thái bằng tay.

### <a id="rate-limited"></a>Rate limit nhiều (`RateLimitedSpike`)
- Một client bị throttle. Nếu là chính web app (vòng retry lỗi), sửa client; nếu là lạm dụng, chặn ở edge.

### <a id="secret-in-logs"></a>Log có vẻ chứa bí mật (`SecretInLogs`, P2)
- **Ý nghĩa:** Collector bỏ một dòng log còn giống token, webhook hoặc URL có mật khẩu. Dòng đó không tới Loki, nhưng vẫn nằm trong file `tools/run-logs/<process>.err.log`.
- **Kiểm:** `uv run --no-project --with pyyaml python tools/obs-verify.py --live` in tên file và mẫu khớp, **không** in giá trị. Không dán dòng log vào chat hay issue.
- **Xử lý:** sửa chỗ ghi log (truyền id, mã lỗi thay vì cả chuỗi lỗi), thêm một ca vào test redaction của service đó, xoá file log cũ, rồi đổi bí mật nếu nó là thật.

## Monitoring

### <a id="watchdog"></a>Watchdog / pipeline monitoring chết
- Tin nhắn `[P0] Monitoring pipeline failure` đến từ `tools/obs-watchdog.py`. Prometheus hoặc Alertmanager đang chết, hoặc Watchdog không còn được làm mới.
- `docker ps --filter name=glitch-prometheus --filter name=glitch-alertmanager`; `docker start …`. Trong lúc này **không alert nào chạy**; kiểm tay dashboard tiền.
- **Đóng khi:** watchdog gửi `[RESOLVED]`.

### <a id="telemetry-backend-down"></a>Backend telemetry chết (`TelemetryBackendDown`)
- Không ảnh hưởng người dùng. Log và trace nằm chờ trong queue bền vững của Collector (tối đa 10 phút retry). `docker start glitch-<job>`.

### <a id="alert-delivery"></a>Alert không tới Slack (`AlertNotificationsFailing`, `PrometheusNotificationsDropped`)
- `docker logs glitch-alertmanager`: `invalid_token` hoặc `no_service` nghĩa là webhook bị thu hồi. Tạo webhook mới, ghi vào `alertmanager/secrets/slack_<receiver>`, rồi `curl -X POST localhost:9097/-/reload`.
- Không bao giờ dán URL webhook vào repo, issue hay chat.

### <a id="rule-failures"></a>Rule lỗi (`RuleEvaluationFailures`)
- Prometheus → Rules, cột `lastError`. Thường do many-to-many match. Sửa rule và thêm case vào `rules/tests/alerts_test.yml`.

### <a id="collector-backpressure"></a>Collector nghẽn (`CollectorQueueFilling`, `CollectorDroppingTelemetry`, `LokiIngestionErrors`)
- Backend (Jaeger hoặc Loki) chậm hoặc chết: khởi động lại backend; queue tự xả.
- `refused_*` nghĩa là memory limiter đang từ chối: tìm nguồn log nổ (một service log trong vòng lặp).

### <a id="telemetry-gap"></a>Mất dữ liệu (`TelemetryGap`, `InfraExporterDown`)
- Process sống nhưng gauge nghiệp vụ biến mất: vòng observe trong relay hoặc worker đã chết hoặc lỗi DB. Log `|= "observe"`. Restart unit đó.
- Exporter chết: `docker start glitch-postgres-exporter` / `glitch-redis-exporter`.

### <a id="cardinality"></a>Cardinality cao (`MetricsCardinalityHigh`)
- `topk(10, count by (__name__) ({__name__=~".+"}))`, rồi tìm nhãn nổ: `count by (<label>) (<metric>)`. Bỏ id khỏi nhãn ([metrics.md](metrics.md) §2).

### <a id="service-crash-logged"></a>Tiến trình sập (`ServiceCrashLogged`, P2)
- **Ý nghĩa:** log của một tiến trình có Go panic, `fatal error` hoặc Python traceback nằm ngoài logger JSON: nó đã dừng, hoặc không khởi động được. Tên service trong alert là tên tiến trình (`moderation-worker`), vì lúc đó logger không còn chạy.
- **Kiểm:** dashboard *Logs* → *Crashes*: cả khối panic nằm trong một bản ghi. Dòng đầu là lý do, dòng `/…/file.go:N` hoặc `File "…"` đầu tiên thuộc `services/` là chỗ lỗi.
- **Xử lý:** thiếu cấu hình thì `pnpm services:env`; thiếu bảng thì `pnpm services:migrate`; lỗi code thì sửa và thêm test. Khởi động lại bằng `pnpm services:run`.
- Dòng `DETAIL:` của Postgres bị che vì nó chứa giá trị của hàng dữ liệu. Cần xem thì mở file log trên máy.

### <a id="error-log-burst"></a>Nhiều log lỗi (`ErrorLogBurst`, P3)
- **Ý nghĩa:** hơn 30 dòng `ERROR` trong 10 phút từ một service, kể cả khi request vẫn thành công.
- **Kiểm:** dashboard *Logs* → *Most repeated warnings and errors*: thông điệp là chuỗi hằng nên dòng đứng đầu chính là vấn đề. Mở một dòng rồi theo `trace_id`.
- **Xử lý:** sửa nguyên nhân. Nếu lỗi tự hồi phục và không ai cần xem, nó phải là `WARN` ([logging-contract.md](logging-contract.md) §5).
