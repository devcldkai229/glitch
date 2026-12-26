# GLITCH — Subscription & Entitlement Service API Plan

> **Status:** IMPLEMENTED (S1 + S2 + S3) · cập nhật 2026-11-18 · đề xuất gốc 2026-11-02
> **Scope:** `services/subscription` (:8086, edge `api.localhost/subscription`): plan catalog, subscription lifecycle (giả lập thanh toán), entitlement, quota/usage, invoice giả lập.
> **Evidence:** `services/subscription/migrations/00002–00006` (DDL thật), GLITCH_03 §04 (12 entity), GLITCH_02 FR-100…FR-110, F-036…F-038, design-review DR-08 (GRACE).
> **Trạng thái code (VERIFIED 2026-11-18, branch `feat/subscription-api`):** catalog §3 #1–#16 IMPLEMENTED. Migration `00007` (SX-1…SX-5 và seed §2). Binary: `cmd/api`, `cmd/worker --role=lifecycle|reservations|all`, `cmd/outbox-relay` (Redis + SNS LocalStack). Chi tiết ở §9. **Chưa làm:** phía consumer, tức là Community dùng #13 cho `owned_max`/`member_limit` và Messaging dùng #13 cho `attachment_max_mb` (§5, §7 bước 2).
> **Lưu ý ưu tiên:** trong roadmap, Subscription đứng sau Messaging, Realtime và Home. Plan này tách riêng **S1 tối thiểu** (entitlement để Community/Messaging biết giới hạn) khỏi phần billing đầy đủ, tránh việc xây cả một hệ thống hoá đơn trước khi chat chạy được.

---

## 0. Nguyên tắc

| # | Nguyên tắc | Lý do |
|---|---|---|
| S1 | **Free = không có row.** User hay community không có subscription thì dùng `FREE` entitlement định nghĩa trong code (và seed vào plan `FREE`) | Không tạo hàng triệu row giống hệt nhau; hot path chỉ cần 1 lần dò index trả về rỗng |
| S2 | **Hot path đọc `entitlement_snapshots`**, không join plan → version → entitlements mỗi lần | Snapshot đã được materialize khi có transition; khi đọc chỉ cần 1 range scan trên unique index |
| S3 | **Mọi transition đều fencing bằng `billing_epoch`** + ghi `subscription_transitions.event_id` unique | F-036: webhook đến trùng hoặc sai thứ tự vẫn chỉ tạo 1 transition |
| S4 | **Quota dùng guarded UPDATE**, không đọc rồi mới ghi | F-037: 100 request song song không vượt quota |
| S5 | **Không thu thập thẻ/payment credential** (FR-109). Simulator chỉ bật bằng flag | |

---

## 1. Index inventory (VERIFIED) và đánh giá

| Table | Index | Đánh giá |
|---|---|---|
| plans | `uq_plans_code` | Giữ |
| plan_versions | `UNIQUE(plan_id, revision)` | Giữ |
| | `idx_plan_versions_plan_id (plan_id)` | **DROP**: là left-prefix của unique ngay trên (SX-3) |
| plan_entitlements | `UNIQUE(plan_version_id, feature_key)` | Giữ |
| | `idx_plan_entitlements_plan_version_id` | **DROP**: là left-prefix của unique (SX-3) |
| subscriptions | `idx_subscriptions_active_subscriber (type, id) WHERE status IN (TRIALING, ACTIVE, GRACE)` | **Đổi thành UNIQUE và thêm PAST_DUE.** Hiện tại **không có ràng buộc** nào chặn việc 1 subscriber có 2 subscription đang hiệu lực. Partial unique vừa là invariant vừa là index của hot path (SX-1) |
| | `idx_subscriptions_subscriber_status (type, id, status)` | **Đổi** thành `(subscriber_type, subscriber_id, started_at DESC)`, phục vụ lịch sử subscription có thứ tự (SX-2) |
| | `uq_..._provider_subscription_ref` partial | Giữ |
| | — | **Thêm** `next_transition_at` + partial index cho sweeper (SX-5) |
| subscription_transitions | `UNIQUE(event_id)`, `(subscription_id, effective_at DESC)` | Giữ |
| entitlement_snapshots | `UNIQUE(subscriber_type, subscriber_id, feature_key)` | Giữ (hot) |
| | `(expires_at)` | **Đổi** thành partial `WHERE expires_at IS NOT NULL` (SX-4) |
| usage_periods | `UNIQUE(type, id, feature, period_start)` | Giữ (hot) |
| usage_reservations | `UNIQUE(operation_key)`, partial `(state, leased_until) WHERE RESERVED` | Giữ |
| usage_events | `UNIQUE(event_key)`, `(subscriber_id, feature_key, occurred_at DESC)` | Giữ |
| invoices | `uq_invoice_number`, `(subscriber_id, issued_at DESC)` | Giữ |
| payment_simulator_events | `UNIQUE(event_key)`, `(invoice_id)` | Giữ |

### Migration đề xuất `00007_api_access_paths.sql` (PROPOSED)

```sql
-- +goose Up
-- SX-1: 1 subscription "current" cho mỗi subscriber (invariant + hot lookup)
DROP INDEX subscription.idx_subscriptions_active_subscriber;
CREATE UNIQUE INDEX uq_subscriptions_current
    ON subscription.subscriptions (subscriber_type, subscriber_id)
    WHERE status IN ('TRIALING', 'ACTIVE', 'PAST_DUE', 'GRACE');

-- SX-2: lịch sử theo thời gian
DROP INDEX subscription.idx_subscriptions_subscriber_status;
CREATE INDEX idx_subscriptions_subscriber_history
    ON subscription.subscriptions (subscriber_type, subscriber_id, started_at DESC);

-- SX-3: redundant left-prefix
DROP INDEX subscription.idx_plan_versions_plan_id;
DROP INDEX subscription.idx_plan_entitlements_plan_version_id;

-- SX-4
DROP INDEX subscription.idx_entitlement_snapshots_expires_at;
CREATE INDEX idx_entitlement_snapshots_expiring
    ON subscription.entitlement_snapshots (expires_at) WHERE expires_at IS NOT NULL;

-- SX-5: 1 sweeper thay vì 3 (trial_end / current_period_end / grace_until)
ALTER TABLE subscription.subscriptions
    ADD COLUMN next_transition_at timestamptz,
    ADD COLUMN scheduled_plan_version_id uuid REFERENCES subscription.plan_versions (id);  -- downgrade cuối kỳ
CREATE INDEX idx_subscriptions_due
    ON subscription.subscriptions (next_transition_at)
    WHERE status IN ('TRIALING', 'ACTIVE', 'PAST_DUE', 'GRACE');

-- Outbox: tạo cmd/outbox-relay + sửa next_attempt_at theo event-backbone §2.1
-- +goose Down …
```

`next_transition_at` = `min(trial_end, current_period_end, grace_until)` theo state, do application tính lại trong **mỗi transition**. Nhờ vậy sweeper chỉ cần một query duy nhất là `WHERE next_transition_at <= now() ORDER BY next_transition_at LIMIT 100 FOR UPDATE SKIP LOCKED`.

---

## 2. Feature keys v1 (seed qua migration, không có admin UI ở v1)

| feature_key | Scope | FREE | PLUS (USER) | COMMUNITY_PRO | Consumer |
|---|---|---|---|---|---|
| `community.owned_max` | USER | 5 | 50 | — | Community #1 (quota tạo community) |
| `community.member_limit` | COMMUNITY | 500 | — | 50 000 | Community (`communities.member_limit`) |
| `community.channel_max` | COMMUNITY | 100 | — | 500 | Community #37 |
| `message.attachment_max_mb` | COMMUNITY | 10 | — | 100 | Messaging #23 |
| `upload.storage_mb_month` | COMMUNITY | 1 024 | — | 51 200 | Messaging #24 (metered, S3) |
| `ai.tokens_month` | USER/COMMUNITY | 0 | 200K | 2M | AI (sau này, metered, FR-108) |
| `media.live_minutes_month` | COMMUNITY | 0 | — | 3 000 | Media (sau này) |

Các con số trên là **placeholder**, owner/product phải chốt (GLITCH_03 §12: "plan quota numbers require product decision").

---

## 3. API catalog

Phase: **S1** = catalog + entitlement nội bộ · **S2** = subscribe/cancel giả lập + invoice · **S3** = quota metered + usage dashboard.

### 3.1 Public (Bearer)

| # | Method & path | Mục đích | Auth | Query / index | Phase |
|---|---|---|---|---|---|
| 1 | `GET /v1/plans?scope=USER\|COMMUNITY` | Catalog đang bán + entitlement | public (optional auth) | Bảng chỉ vài chục row. ETag = max(version); `Cache-Control: public, max-age=300` | S1 |
| 2 | `GET /v1/me/billing` | Subscription hiện tại của user + entitlement + usage tháng này (1 call cho trang Billing) | self | §4.1 + `usage_periods` unique, gửi trong 1 batch | S1 |
| 3 | `GET /v1/communities/{id}/billing` | Như #2 cho community | MANAGE_COMMUNITY (Community #57 ở mức community) | như #2 | S2 |
| 4 | `POST /v1/subscriptions` `{subscriber_type, subscriber_id, plan_code}` + `Idempotency-Key` | Checkout giả lập: TRIALING (nếu plan có trial) hoặc ACTIVE + invoice ISSUED | self / owner community | §4.2. `uq_subscriptions_current` chặn subscribe 2 lần | S2 |
| 5 | `POST /v1/subscriptions/{id}/change-plan` `{plan_code}` + `If-Match` | Upgrade: hiệu lực ngay, có invoice chênh lệch. Downgrade: đặt `scheduled_plan_version_id`, áp dụng cuối kỳ | owner | PK + epoch | S2 |
| 6 | `POST /v1/subscriptions/{id}/cancel` `{at_period_end:true}` | Huỷ (FR-101) | owner | PK + epoch | S2 |
| 7 | `POST /v1/subscriptions/{id}/resume` | Bỏ lệnh huỷ cuối kỳ | owner | PK + epoch | S2 |
| 8 | `GET /v1/subscriptions/{id}/transitions?cursor=` | Lịch sử chuyển trạng thái (audit) | owner | `(subscription_id, effective_at DESC)` | S2 |
| 9 | `GET /v1/invoices?subscriber_type=&subscriber_id=&cursor=` | Danh sách invoice | owner | `idx_invoices_subscriber_issued` keyset `(issued_at, id)` | S2 |
| 10 | `GET /v1/invoices/{id}` | Invoice kèm lines | owner | PK + `UNIQUE(invoice_id, source_usage_key)` prefix | S2 |
| 11 | `GET /v1/usage?subscriber_type=&subscriber_id=&feature=` | Lượng đã dùng, hạn mức, ngày reset (FR-110) | owner | `usage_periods` unique + 30 ngày `usage_events` | S3 |
| 12 | `POST /v1/dev/payment-simulator/invoices/{id}` `{outcome: SUCCEEDED\|FAILED, event_key}` | Giả lập webhook, kể cả gửi trùng hoặc sai thứ tự (FR-106) | chỉ khi `SUBSCRIPTION_SIMULATOR=enabled` | §4.3 | S2 |

### 3.2 Internal (internal key, không qua public router)

| # | Route | Consumer | Mục đích | Phase |
|---|---|---|---|---|
| 13 | `POST /internal/v1/entitlements/resolve` `{subscriber_type, subscriber_id, features:[…]}` | Community, Messaging, AI, Media | `{features:{key:{allowed, limit}}, policy_version, source: SNAPSHOT\|FREE_DEFAULT}` | S1 |
| 14 | `POST /internal/v1/quota/reserve` `{operation_key, subscriber, feature, units, lease_seconds}` | AI, Media, upload | Giữ chỗ quota (FR-103) | S3 |
| 15 | `POST /internal/v1/quota/{operation_key}/commit` `{units_actual}` | — | Chuyển reserved → consumed và ghi `usage_events` | S3 |
| 16 | `POST /internal/v1/quota/{operation_key}/release` | — | Trả lại phần đã giữ | S3 |

### 3.3 Workers (1 binary `cmd/worker --role=…`)

| Role | Index | Việc |
|---|---|---|
| `lifecycle` | `idx_subscriptions_due` (SX-5) | TRIALING→ACTIVE (tạo invoice), gia hạn cuối kỳ, PAST_DUE→GRACE→EXPIRED, áp dụng downgrade đã hẹn |
| `reservations` | partial `(state, leased_until) WHERE RESERVED` | Reservation hết lease → EXPIRED và trả lại `reserved` |
| `relay` | outbox | event-backbone §2 |

---

## 4. Hot paths

### 4.1 Resolve entitlement (#13), được gọi nhiều nhất

```sql
SELECT feature_key, allowed, hard_limit, policy_version, expires_at
  FROM subscription.entitlement_snapshots
 WHERE subscriber_type = $1 AND subscriber_id = $2
   AND feature_key = ANY($3)
   AND (expires_at IS NULL OR expires_at > now());
```

- Một range scan trên unique index.
- Feature nào không có row thì dùng `FREE` default trong code (S1).
- Consumer cache theo `(subscriber, policy_version)` với TTL 60s. Event `entitlement.changed` xoá cache ngay.
- Với thao tác trả phí có ghi (FR-102, *"cannot blindly accept stale for paid writes"*): consumer gọi thẳng, bỏ qua cache.

### 4.2 Transition (#4–#7, worker, simulator): một mẫu dùng chung

```sql
BEGIN;
UPDATE subscription.subscriptions
   SET status = $to, plan_version_id = coalesce($new_pv, plan_version_id),
       current_period_start = …, current_period_end = …, grace_until = …,
       next_transition_at = $next, billing_epoch = billing_epoch + 1,
       version = version + 1, updated_at = now()
 WHERE id = $sid AND status = $from AND billing_epoch = $expected_epoch
RETURNING billing_epoch;                     -- 0 row → 409 / bỏ qua (event cũ, F-036)
INSERT INTO subscription.subscription_transitions (id, subscription_id, from_status, to_status,
       effective_at, cause, event_id, actor_user_id) VALUES (…);   -- UNIQUE(event_id): trùng → ROLLBACK, trả kết quả cũ
-- rebuild snapshot cho subscriber (≤ 10 feature)
DELETE FROM subscription.entitlement_snapshots WHERE subscriber_type=$t AND subscriber_id=$id;
INSERT INTO subscription.entitlement_snapshots (…, policy_version)
SELECT …, $new_epoch FROM subscription.plan_entitlements WHERE plan_version_id = $pv;   -- UNIQUE prefix
INSERT INTO subscription.outbox_events (… 'entitlement.changed' …);
SELECT pg_notify('subscription_outbox', '');
COMMIT;
```

- Status EXPIRED hoặc CANCELED: xoá snapshot, quay về FREE default. Plan hết hạn thì **quyền không được vượt plan**, kể cả khi role cho phép (FR-102).
- F-038 (plan hết hạn khi đang livestream): Media chỉ được cấp grant mới khi có entitlement. Session đang chạy được giữ tới hết `grace_until` (đã có trong schema).

### 4.3 Payment simulator (FR-106, F-036)

```sql
INSERT INTO subscription.payment_simulator_events (id, invoice_id, event_key, simulated_status, simulated_at)
VALUES (…) ON CONFLICT (event_key) DO NOTHING RETURNING id;   -- 0 row → webhook trùng → trả 200 với trạng thái hiện tại
```
Sau đó: `UPDATE invoices SET status='PAID', paid_at … WHERE id=$1 AND status='ISSUED'`. Kết quả FAILED thì chuyển subscription ACTIVE → PAST_DUE theo §4.2. Event của invoice thuộc epoch cũ sẽ không khớp `billing_epoch`, nên bị bỏ qua.

### 4.4 Quota reserve (FR-103, F-037)

```sql
BEGIN;
INSERT INTO subscription.usage_periods (id, subscriber_type, subscriber_id, feature_key,
       period_start, period_end, hard_limit)
VALUES (…) ON CONFLICT (subscriber_type, subscriber_id, feature_key, period_start) DO NOTHING;

INSERT INTO subscription.usage_reservations (id, usage_period_id, operation_key, units, state, leased_until)
SELECT $rid, p.id, $op, $units, 'RESERVED', now() + $lease
  FROM subscription.usage_periods p
 WHERE p.subscriber_type=$t AND p.subscriber_id=$s AND p.feature_key=$f AND p.period_start=$ps
ON CONFLICT (operation_key) DO NOTHING
RETURNING usage_period_id;                   -- 0 row → retry của cùng operation → trả kết quả cũ, ROLLBACK

UPDATE subscription.usage_periods
   SET reserved = reserved + $units, counter_version = counter_version + 1, updated_at = now()
 WHERE id = $pid AND (hard_limit IS NULL OR consumed + reserved + $units <= hard_limit)
RETURNING consumed, reserved, hard_limit;    -- 0 row → ROLLBACK, 409 QUOTA_EXCEEDED
COMMIT;
```

- `CHECK (consumed + reserved <= hard_limit)` là lưới an toàn thứ hai.
- Commit: `reserved -= reserved_units, consumed += actual` trong 1 UPDATE, kèm `usage_reservations.state='COMMITTED'` (`WHERE state='RESERVED'`) và INSERT `usage_events` (`event_key` unique).

---

## 5. Tích hợp với Community (`member_limit`)

`communities.member_limit` là **snapshot** của entitlement. Có 2 cách giữ nó đồng bộ:

| Cách | Trade-off |
|---|---|
| **A. Community tiêu thụ `entitlement.changed` qua SQS** ← đề xuất | Đúng pattern event-driven. Nhưng cần thêm queue `glitch-local-community` vào `consumer_queues`, tức là phải **chạy Terraform apply trên LocalStack** → cần owner duyệt (GL-ADR-006) |
| B. Community gọi #13 khi tạo community và khi owner mở trang billing, rồi PATCH snapshot | Không cần hạ tầng mới, nhưng limit có thể cũ tới lần refresh kế tiếp |

Đề xuất: **dùng B ở S1** (Community chưa có consumer nào), **chuyển sang A ở S2** khi đã duyệt queue.

---

## 6. Quyết định cần owner chốt

| ID | Câu hỏi | Đề xuất |
|---|---|---|
| D-S1 | Con số quota/giá (bảng §2) | Product chốt; v1 dùng placeholder |
| D-S2 | Có cần Subscription ở milestone tốt nghiệp không | Chỉ làm **S1** (catalog + #13 + seed). S2/S3 làm khi có tính năng trả phí thật (AI/Media) |
| D-S3 | Queue `glitch-local-community` (Terraform apply LocalStack) | Chờ duyệt; trong thời gian đó dùng cách B ở §5 |
| D-S4 | Thêm cột `next_transition_at`, `scheduled_plan_version_id` | Đồng ý (SX-5) |
| D-S5 | Proration khi upgrade | Đơn giản: invoice = chênh lệch × số ngày còn lại / số ngày của kỳ, làm tròn xuống; ghi rõ là giả lập |

## 7. Thứ tự build

1. Migration `00007` + seed plan FREE/PLUS/COMMUNITY_PRO + entitlements.
2. #1, #13 (+ Community dùng #13 cho `community.owned_max`, `member_limit` lúc tạo community; Messaging dùng cho `attachment_max_mb`).
3. #2 (trang Billing đọc dữ liệu thật).
4. S2: #4–#10, #12, worker lifecycle, relay.
5. S3: quota #14–#16, #11.

## 8. Definition of done

- **F-036:** gửi cùng 1 `event_key` 5 lần và gửi event cũ sau event mới → chỉ có 1 transition, state cuối đúng.
- **F-037:** 100 lệnh reserve song song khi chỉ còn 10 đơn vị quota → đúng 10 thành công, `consumed + reserved ≤ hard_limit`.
- **F-038:** chạy virtual time qua `grace_until` → snapshot bị xoá, #13 trả FREE, Media không cấp grant mới.
- **SX-1:** 2 lệnh subscribe song song cho cùng 1 subscriber → 1 nhận 201, 1 nhận 409.
- **EXPLAIN** #13 và §4.4: Index Scan trên unique, không có Seq Scan.

## 9. As built (2026-11-18)

- **Một `Mutate` dùng chung** cho #5–#7, worker lifecycle và payment event. Nó khoá dòng subscription trước, invoice sau; lệch `If-Match` trả 412; mỗi transition tăng `billing_epoch` (S3). Domain (`domain/subscription/lifecycle.go`) chỉ **quyết định** (`Due`, `PaymentSucceeded`, `PaymentFailed`, `Prorate`), store thì áp dụng: transition, invoice, snapshot và outbox nằm trong cùng một transaction.
- **Lifecycle:**
  - TRIALING → ACTIVE (có invoice), hoặc → CANCELED nếu đã huỷ trong lúc trial.
  - ACTIVE → gia hạn (áp downgrade đã hẹn nếu có) hoặc → CANCELED (huỷ cuối kỳ). Nếu cuối kỳ còn invoice chưa trả thì → PAST_DUE, không phát hành invoice chồng.
  - PAST_DUE (3 ngày) → GRACE (7 ngày) → EXPIRED.
  - Thanh toán thành công trong PAST_DUE/GRACE → ACTIVE; nếu kỳ đã hết thì mở kỳ mới kèm invoice mới.
  - Các thời lượng này là placeholder (D-S1).
- **Một invoice mở cho mỗi subscription** (`uq_invoices_open_subscription`), nên payment event luôn chỉ đúng một khoản nợ. Event cho invoice đã PAID hay VOID được ghi lại rồi bỏ qua (F-036, có test: event trùng ×5 và FAILED đến sau SUCCEEDED).
- **Trial chỉ một lần** cho mỗi subscriber: đã từng có subscription thì đăng ký lại sẽ ACTIVE ngay.
- **Snapshot:** `policy_version` lấy từ sequence (tăng đơn điệu qua các lần huỷ và đăng ký lại). GRACE đặt `expires_at = grace_until`; huỷ cuối kỳ đặt `expires_at = current_period_end`. Vì vậy quyền hết hạn đúng giờ kể cả khi worker trễ (F-038, có test).
- **Upgrade** (tier cao hơn) có hiệu lực ngay, kèm invoice prorated khi ACTIVE (D-S5); nếu còn invoice chưa trả thì trả 409. **Downgrade** được hẹn tới cuối kỳ (`scheduled_plan_version_id`).
- **Quota (#14–#16):** dùng upsert period + reservation idempotent theo `operation_key` + UPDATE có guard (F-037: 100 request song song, còn 10 đơn vị → đúng 10 thành công, có test). Commit nhỏ hơn số đã giữ thì phần dư được trả lại; reservation hết lease do worker `reservations` trả về. Khi limit bị hạ giữa kỳ, `hard_limit` không bao giờ thấp hơn mức đã dùng hoặc đang giữ (`chk_usage_periods_capacity`).
- **Key internal tách theo caller:** `SUBSCRIPTION_INTERNAL_API_KEY` (#13, chỉ đọc) và `SUBSCRIPTION_QUOTA_KEY` (#14–#16). Key ≥ 32 ký tự và phải khác nhau (fail-fast). Traefik chặn `/subscription/internal`. Riêng `GET /subscription/v1/plans` là public, có ETag theo scope và `Cache-Control: public, max-age=300`.
- **Phân quyền:** subscriber USER chỉ là chính người gọi. COMMUNITY: đọc cần `MANAGE_COMMUNITY`, thay đổi trạng thái trả phí cần là owner (Community #65, fail-closed). Bị từ chối thì trả 404 để không dò được id.
- **#12** chỉ tồn tại khi `SUBSCRIPTION_SIMULATOR=enabled`; khi tắt thì trả 404 như route không tồn tại.
- **Test:** unit cho mọi nhánh của state machine. Integration (Postgres thật, virtual time) cho: trial → expiry, SX-1 (10 subscribe song song → 1 thành công), F-036, upgrade prorated rồi downgrade áp ở kỳ gia hạn, F-037 + commit/release/expire, hợp đồng HTTP (public, 401/404/412/428, cô lập key), EXPLAIN của #13, current và due.

## 10. Enforcement and payments (2026-11-19)

**Enforcement (IMPLEMENTED).** Community calls #13 for `community.owned_max` (owner) and `community.channel_max` (in the create transaction) and stores `community.member_limit` on create; `community/cmd/worker` re-resolves it on `entitlement.changed` (§5 option A, queue `glitch-local-community`). Messaging calls #13 for `message.attachment_max_mb` and reserves `upload.storage_mb_month` at #23 (asset id = operation key), commits the real size at #24, releases on failure. Over-limit → 409 `QUOTA_EXCEEDED {feature, limit}`; Subscription unreachable → 503 (fail closed). The old constants remain hard ceilings.

**Payments (IMPLEMENTED, GL-ADR-028; collected by the Payment Service since 2026-12-02, GL-ADR-059 — saga `invoicepay.v1`, the card vault and the PayOS webhook live in `services/payment`; the routes below keep their shape).** Prices are VND (PLUS 99.000 ₫, COMMUNITY_PRO 399.000 ₫). Routes: `GET|POST /v1/payment-methods`, `DELETE /v1/payment-methods/{id}`, `POST /v1/payment-methods/{id}/default`, `POST /v1/invoices/{id}/checkout {provider: PAYOS|CARD, payment_method_id?}` (+ `Idempotency-Key`), `GET /v1/payments/{id}` (refreshes a pending PayOS link), public `POST /v1/webhooks/payos` (checksum signature). Cards are simulated (no processor): Luhn/expiry/CVC checks, only brand/last4/expiry/holder + HMAC fingerprint stored, test cards `…0002` declined and `…9995` insufficient funds. All outcomes go through `Store.PaymentEvent` with event_key = attempt id (once). The worker charges the default card for open invoices (renewals). Local development uses `cmd/payos-mock` (loopback, same API and signatures).
