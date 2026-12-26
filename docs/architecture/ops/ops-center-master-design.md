# GLITCH Operations Center: master design

| | |
|---|---|
| Trạng thái | **Draft**. Quyết định kiến trúc nằm ở GL-ADR-068 (Proposed). Owner đã chốt (2026-12-10): danh tính staff là realm trong Identity (D1), đợt đầu làm Phase 0–3 |
| Ngày | 2026-12-10 |
| Đầu vào | Định hướng kiến trúc của owner (§1), đối chiếu repo (§2), research UI admin/ops (§9.1). Contract: [contracts/ops/](../../../contracts/ops/) |
| Phạm vi | Bảng điều khiển vận hành cho staff GLITCH: phân quyền, xác thực staff, audit, phê duyệt, quyền riêng tư, 15 khu vực chức năng, UI |
| Quy ước | Tên bảng, route, ngưỡng và đường dẫn frontend trong tài liệu này là **ứng viên** cho tới khi ADR được duyệt và phần thiết kế chi tiết của từng phase xong. Trạng thái code ghi là IMPLEMENTED / PARTIAL / PLANNED |

---

## 0. Tóm tắt

1. **Không có "siêu admin".** RBAC cấp nền tảng gồm 8 vai trò và một danh mục quyền dạng `domain.resource.action`. `PLATFORM_ADMIN` chỉ quản trị quyền, không tự có quyền nghiệp vụ.
2. **Identity là nơi giữ danh tính staff.** Staff nằm trong một realm riêng, tách khỏi tài khoản người dùng. Có MFA bắt buộc (TOTP từ Phase 1; WebAuthn thêm ở Phase 4 cùng UI và trở thành cách ưu tiên), phiên ops lưu phía server, token ops sống 5 phút, xác thực lại (step-up) cho hành động rủi ro, và thu hồi phiên tức thì. **Không dùng Cognito**: đã bị gỡ theo GL-ADR-065; lý do và phương án so sánh ở §1.2.
3. **`apps/ops` là app Next.js độc lập**, có BFF và phiên riêng, chạy trên origin riêng. Nó dùng chung design token và primitive với `apps/web` qua thư viện mới `libs/ts/ui`.
4. **Mỗi service tự mở `/ops/v1/*` và tự kiểm quyền.** Không có backend admin trung tâm giữ dữ liệu nghiệp vụ. BFF của ops chỉ gom và định dạng dữ liệu.
5. **Audit theo từng miền có trước mọi thao tác ghi.** Ghi cùng transaction, append-only, giữ 365 ngày cho hành động của operator. Phê duyệt bốn mắt (hai người khác nhau) cho hành động cấp T3. Break-glass gắn với một case, có thời hạn, cần người duyệt độc lập.
6. **UI theo chuẩn các console lớn:** command palette (Ctrl+K), trang danh sách với bộ lọc và view đã lưu, trang chi tiết "360" kèm timeline, hàng đợi xử lý bằng bàn phím, dialog hành động phân theo mức rủi ro, che dữ liệu cá nhân mặc định, và trình xem audit theo kiểu Okta System Log.
7. **Thứ tự làm theo owner:** bảo mật staff, rồi audit miền, rồi sửa lỗ hổng `operator_id` của Payment, rồi thực thi trạng thái tài khoản trong Identity. Sau đó mới tới khung UI và từng khu vực (§13).

---

## 1. Định hướng của owner và cách plan xử lý

### 1.1 Bảng đối chiếu

| # | Quyết định của owner | Trong plan |
|---|---|---|
| 1 | RBAC chi tiết, quyền có phạm vi, phân quyền theo tài nguyên. 8 vai trò. `PLATFORM_ADMIN` là vai trò quản trị, không phải superuser. Cấm tự nâng quyền, uỷ quyền trái phép và tự duyệt | Giữ nguyên (§5) |
| 2 | MFA bắt buộc cho staff | Giữ nguyên (§6) |
| 2 | Ranh giới danh tính staff riêng, **ưu tiên Cognito**, cân nhắc user pool riêng cho staff | **Điều chỉnh**: khuyến nghị realm staff ngay trong Identity. Lý do và so sánh ở §1.2. Cần owner chốt (D1) |
| 2 | Token ops ngắn hạn, phiên phía server, bằng chứng MFA, step-up, thu hồi tức thì, kiểm quyền theo thời điểm hiện tại. `client_id` một mình không phải bằng chứng | Giữ nguyên (§6) |
| 2 | Sửa lỗ hổng danh tính operator của Payment trước khi bật Payment Ops | Giữ nguyên, Phase 2 (§2, §13) |
| 3 | `apps/ops` Next.js độc lập, BFF, phiên, deploy riêng, menu theo quyền. Dùng lại UI và token. Không có backend admin trung tâm | Giữ nguyên. Hiện **chưa có** thư viện UI dùng chung nên phải tách ra `libs/ts/ui` (§9.7) |
| 4 | Mặc định không xem nội dung riêng tư. Có bằng chứng báo cáo và break-glass chặt. Không mạo danh người dùng, không xem mật khẩu, không SQL tuỳ ý, không shell hạ tầng | Giữ nguyên (§8). Phát hiện thêm: báo cáo tin nhắn hiện **mất bằng chứng** khi tin bị xoá (§2) |
| 5 | Mỗi service mở `/ops/v1/*`. Identity giữ staff, vai trò và phiên ops. Service tự giữ luật nghiệp vụ | Giữ nguyên (§4, §10) |
| 6 | Audit trước khi bật thao tác ghi. Các trường bắt buộc. Giữ 365 ngày. Có cơ chế phê duyệt. Tìm kiếm audit tập trung làm sau | Giữ nguyên (§7) |
| 7 | 15 khu vực. AI Control Center đầy đủ | Giữ nguyên (§9.8, §11) |
| 8 | Hạ tầng, DB, secret và Grafana/log không giới hạn nằm ngoài console. Mặc định chạy local | Giữ nguyên (§4, §15) |
| 9 | Đối chiếu repo, viết master design, làm từng bước | Đối chiếu ở §2. Plan này là khung master design. Thiết kế chi tiết từng phase nằm trong ADR và contract (§13 Phase 0) |

### 1.2 Danh tính staff: Cognito hay realm trong Identity

Cognito đã bị gỡ khỏi GLITCH:
- Việc tạo 49.501 user demo trong tháng 12/2026 tốn $217.
- GL-ADR-065 chuyển Identity thành nơi cấp token. Pool đã xoá ngày 2026-12-05.
- Luật bảo mật của repo cấm đưa lại IdP trả phí khi chưa có ADR và ước tính chi phí đầy đủ.

| Tiêu chí | A. Realm staff trong Identity (**khuyến nghị**) | B. User pool Cognito riêng cho staff |
|---|---|---|
| Chi phí | Không phát sinh chi phí AWS | Tính theo MAU và tính năng MFA nâng cao. Phải có bảng chi phí đầy đủ trước khi quyết (quy tắc cost disclosure) |
| Phù hợp kiến trúc | Đúng GL-ADR-065: một nhà cấp token và một cách quản lý khoá | Đảo một phần GL-ADR-065. Thêm Terraform `live/dev` (AWS thật) và một issuer thứ hai |
| Thu hồi tức thì, quyền hiện tại | Phiên ops nằm cùng chỗ với vai trò nên kiểm tra trực tiếp | Vẫn phải tự xây phiên ops và kho vai trò. Cognito chỉ lo phần đăng nhập |
| MFA | Tự làm WebAuthn và TOTP bằng thư viện Go đã được kiểm chứng (phụ thuộc mới, cần review) | Có sẵn TOTP. WebAuthn tuỳ gói |
| Rủi ro | Tự làm xác thực nên cần security review kỹ và test âm đầy đủ | Phụ thuộc nhà cung cấp, ràng buộc vùng AWS, phải dọn state Terraform |
| Cô lập | Bảng, issuer, khoá ký và endpoint riêng, chỉ ops BFF gọi được | Cô lập tự nhiên ở mức pool |

**Khuyến nghị A**, với các điều kiện cô lập sau:
- bảng `identity.staff_*` tách khỏi `auth_accounts`;
- issuer riêng (`https://auth.glitch.local/ops`) và khoá ký riêng (`AUTH_OPS_SIGNING_KEY_FILE`, nằm ngoài repo);
- JWKS ops chỉ mở trong mạng nội bộ;
- endpoint đăng nhập staff không đi qua edge công khai.

Nếu owner vẫn chọn B, plan giữ nguyên mọi thứ khác. Chỉ thay bước đăng nhập ở §6.2, và phải có ước tính chi phí trước khi chạy Terraform.

---

## 2. Đối chiếu repo (2026-12-10)

| Chủ đề | Hiện trạng | Bằng chứng | Ảnh hưởng tới plan |
|---|---|---|---|
| Số ADR | Kế tiếp là **GL-ADR-068** | `docs/architecture/architecture-decisions.md` dừng ở 067. Không file nào nhắc 068 | Phase 0 |
| RBAC trong community | IMPLEMENTED: role có priority, bit allow/deny 128 bit (33 quyền), override theo kênh, thứ bậc | `services/community/internal/domain/role/{bits,evaluate,effective,hierarchy}.go` | Giữ nguyên. Ops không thay authz của community |
| RBAC nền tảng | **Chưa có.** Token không chứa vai trò. Identity không có vai trò staff | `services/identity` | Phase 1 |
| Quyền lẻ cấp nền tảng | PARTIAL: `cosmetics.designers`, cấp bằng tool chạy tay `tools/cosmetics-designer.mjs` | `services/cosmetics/migrations/00002_designer_studio.sql` | Gộp thành quyền `cosmetics.designer.grant` (Phase 9) |
| Operator của Payment | **Lỗ hổng**: `POST /internal/v1/refunds/{id}/retry` và `/manual-settle` lấy `operator_id` **từ body JSON**, chỉ cần internal key dùng chung. Ai có key cũng mạo danh được operator | `services/payment/internal/adapters/inbound/http/mux.go:239-277` | Phase 2. Kiểm cùng mẫu ở Commerce `POST /internal/v1/gift-sends/{id}/refund` |
| Trạng thái tài khoản | PARTIAL: enum có `SUSPENDED`. Đăng nhập và refresh chặn `SUSPENDED`/`DEACTIVATED`/`DELETED`. **Không thao tác nào đặt `SUSPENDED`.** Access token đã cấp vẫn dùng được tối đa 15 phút. Community resolver chặn tài khoản không `ACTIVE` sau khi cache TTL hết; các service khác chưa kiểm. WebSocket của Realtime không bị ngắt | `localauth/provider.go:218-232`, `localauth/store.go:391-441`, `community/.../identityclient/resolver.go` | Phase 3 |
| MFA | **Chưa có** | Không có TOTP hay WebAuthn trong mã nguồn Identity | Phase 1 |
| Bảng audit | IMPLEMENTED theo từng miền: `identity.user_sessions_audit`, `community.access_policy_audit`, `cosmetics.audit`, `payment.intent_transitions`, `search.rag_query_audit`, `lens.audit_events` (30 ngày) | `docs/observability/security-audit.md` | Thêm cột cho operator và giữ 365 ngày cho dòng `OPERATOR` (§7) |
| Báo cáo tin nhắn | IMPLEMENTED cho moderator của community (GL-ADR-056). **Không chụp bằng chứng**: báo cáo chỉ trỏ tới `message_id`, FK có `ON DELETE CASCADE`. Khi xoá tin, tombstone xoá luôn nội dung của các bản sửa | `messaging/migrations/00019_message_reports.sql`, `postgres/m3.go` `TombstoneCleanupSQL` | Cần snapshot bằng chứng khi có báo cáo (§8.2, Phase 6) |
| Ngân sách AI | IMPLEMENTED: giữ chỗ nguyên tử bằng Redis Lua, theo community và theo tháng (`ai:budget:{community}:{yyyymm}`). Hạn mức lấy từ env | `libs/py/glitch_ai/.../guard/budget.py` | AI Control Center đọc dùng, rồi thêm ghi đè (§11) |
| Danh sách provider AI | PARTIAL: YAML tĩnh trong từng service (`config/ai-profiles.yaml` × 6) | catchup, interpreter, lens, qa, search, voice-memory | Mỗi service mở `/ops/v1/ai/profiles`, ban đầu chỉ đọc |
| Thống kê dùng AI | PARTIAL: chỉ có metric (`ai_requests_total`) và bộ đếm Redis. Không có sổ cái bền vững | | Phase 8 |
| Công tắc khẩn cấp AI | PARTIAL: env (`LENS_ENABLED`, `LENS_HYBRID`…), phải khởi động lại mới có hiệu lực | | Cờ runtime theo service (Phase 8) |
| Thư viện UI | **Không có thư viện dùng chung.** Primitive shadcn base-nova nằm trong `apps/web/src/components/ui`. Chưa có data table, command palette hay chart. `pnpm-workspace.yaml` chỉ có `apps/web` | | Tách `libs/ts/ui` (Phase 4) |
| Edge | Traefik chặn `/*/internal` (`glitch-deny-edge`). gateway-auth chỉ có một `AUTH_CLIENT_ID` | `deploy/gateway/dynamic/routes.yml`, `gateway-auth/internal/config` | Ops không đi qua edge công khai (§4.2) |
| Observability | Prometheus, Alertmanager, Grafana (:3001), Loki, Jaeger. Có quy chuẩn alert và DoD | `deploy/docker/observability/`, `docs/observability/` | System Health chỉ đọc qua các query trong allowlist (§9.8) |
| Cổng local | web :3000, Grafana :3001 | | Ứng viên: `apps/ops` :3002 trên origin `ops.localhost` |

---

## 3. Nguyên tắc bất biến

1. **Danh tính operator chỉ lấy từ token ops đã xác minh.** Không bao giờ lấy từ body, header tự khai hay internal key.
2. **Service chủ miền là authority.** Ops BFF và UI chỉ hiển thị và gom dữ liệu. Ẩn nút trên UI không thay được kiểm tra ở server.
3. **Thao tác nào cũng có tên.** Không có màn sửa trường tuỳ ý hay SQL tuỳ ý. Mỗi thao tác là một use case có kiểm quyền, kiểm bất biến, có audit và idempotency.
4. **Audit ghi cùng transaction với thay đổi.** Ghi audit lỗi thì thay đổi rollback. Lần bị từ chối (`DENIED`) cũng được ghi.
5. **Fail closed.** Identity, kho quyền hay audit không sẵn sàng thì thao tác ghi bị từ chối.
6. **Quyền nhỏ nhất và tách nhiệm vụ.** Người xin ≠ người duyệt. Không ai tự gán quyền cho mình. `PLATFORM_ADMIN` không có quyền nghiệp vụ ngầm định.
7. **Nội dung riêng tư đóng theo mặc định.** Chỉ mở qua bằng chứng báo cáo hoặc break-glass (§8).
8. **Giữ ranh giới hiện có**: schema của owner, migration chỉ tiến, contract event, không JOIN chéo schema.

---

## 4. Kiến trúc

### 4.1 Sơ đồ

```
  Trình duyệt của staff (origin riêng ops.localhost)
        │  cookie phiên opaque, __Host-, HttpOnly, SameSite=Strict
        ▼
  apps/ops (Next.js 16): UI + Ops BFF  ─────────────┐
        │  token ops chỉ tồn tại phía server          │ allowlist query
        │  (5 phút, xin từ Identity theo phiên)        ▼
        │                                     Prometheus / Alertmanager API (chỉ đọc)
        ├──► Identity  /ops/auth/*  /ops/v1/staff|roles|sessions|approvals|breakglass
        │              /internal/v1/ops/introspect (service gọi khi ghi)
        ├──► Community /ops/v1/*        ├──► Messaging /ops/v1/*
        ├──► Payment   /ops/v1/*        ├──► Commerce, Subscription, Cosmetics /ops/v1/*
        ├──► Broadcast, Media, Publishing, Realtime /ops/v1/*
        └──► Search, Lens, QA, Catch-up, Interpreter, Voice Memory /ops/v1/*

  Mỗi service: opsauth middleware (thư viện dùng chung) → use case → audit cùng TX → outbox audit.ops.*
```

### 4.2 Mạng và edge

- **Gọi trực tiếp, không qua edge công khai.** Ops BFF gọi service qua URL nội bộ phía server, theo mẫu `*_INTERNAL_URL` đang dùng ở `apps/web`. Trên host công khai `api.localhost`, Traefik thêm luật `glitch-deny-edge` cho mọi đường dẫn `/*/ops/*`, giống cách đang chặn `/internal`.
- **Origin riêng.** `apps/ops` chạy trên `ops.localhost` để cookie không lẫn với `apps/web`. Khi lên môi trường thật, đặt sau VPN hoặc allowlist IP (D2).
- **Header bảo mật.** CSP chặt (không script bên thứ ba), `frame-ancestors 'none'`, `Referrer-Policy: no-referrer`, HSTS khi chạy https.
- **Ngoài console.** Terraform, AWS, quản trị DB, secret và log thô không bao giờ có trong console. Grafana đầy đủ vẫn là công cụ riêng của kỹ sư.

### 4.3 Thư viện dùng chung

| Thư viện | Nội dung |
|---|---|
| `libs/go/platform/opsauth` | Xác minh token ops: issuer ops, RS256, `kid` đã biết, `token_use=ops_access`, `aud=glitch-ops`, còn hạn, `sid`. Ánh xạ vai trò sang quyền theo danh mục có phiên bản. Middleware `Require(perm, tier)`. Client introspection có cache tối đa 10 giây, chỉ dùng cho thao tác ghi. Header lý do, case và phê duyệt. Helper ghi audit |
| `glitch_ai.opsauth` (Python) | Tương tự cho các service AI |
| `contracts/ops/permissions.yaml` | **Nguồn duy nhất** của danh mục quyền và vai trò, có `policy_version`. Sinh ra Go, Python và TS (để UI hiện menu). Mọi thay đổi qua review |

---

## 5. Phân quyền (RBAC cấp nền tảng)

### 5.1 Mô hình

- **Quyền** có dạng `domain.resource.action` và gắn một **mức rủi ro** (§9.5): T0 đọc, T1 nhẹ, T2 quan trọng nhưng đảo ngược được, T3 không đảo ngược được, liên quan tiền hoặc ảnh hưởng rộng.
- **Vai trò** là tập quyền, định nghĩa trong `permissions.yaml`. Một staff có thể giữ nhiều vai trò.
- **Gán vai trò** có `scope`: `global` ở MVP; phạm vi theo thị trường hoặc vùng để dành cho sau. Có `expires_at` tuỳ chọn để cấp quyền có thời hạn.
- **Phân quyền theo tài nguyên** gồm:
  - (a) service chủ miền kiểm luật của tài nguyên (ví dụ không thao tác được trên tài khoản staff liên kết với chính mình);
  - (b) grant break-glass gắn với một case và một tài nguyên cụ thể (§8.3), kiểm qua introspection.
- **Quản trị quyền:**
  - Không ai tự gán quyền cho mình.
  - Gán `PLATFORM_ADMIN` hoặc `SECURITY_AUDITOR` cần một `PLATFORM_ADMIN` khác duyệt.
  - Người duyệt bất kỳ yêu cầu nào phải khác người xin.
  - Đổi vai trò có hiệu lực ngay: mọi phiên ops của người đó được làm mới quyền, hoặc bị thu hồi nếu bị bớt quyền.

### 5.2 Danh mục quyền (ứng viên)

| Miền | Quyền (mức rủi ro) |
|---|---|
| identity | `user.read` (T0, email bị che) · `user.pii.reveal` (T2) · `user.sessions.revoke` (T2) · `user.suspend` / `user.unsuspend` (T2) · `user.disable` (T3) · `staff.read` (T0) · `staff.manage` (T3) · `staff.mfa.reset` (T3) · `role.assign` (T3) · `session.revoke_staff` (T2) |
| community | `community.read` (T0) · `community.takedown` / `community.restore` (T2) · `community.ai.disable` (T2) · `discovery.delist` (T2) · `member.read` (T0) |
| messaging | `report.read` (T0, bằng chứng) · `report.resolve` (T1) · `message.remove` (T2) · `content.breakglass` (T3, theo case) |
| broadcast/media | `live.read` (T0) · `live.terminate` (T2) · `voice.disconnect` (T2) |
| publishing | `glint.read` (T0) · `glint.takedown` (T2) |
| commerce | `wallet.read` (T0) · `gift.refund` (T3) · `reconciliation.read` (T0) |
| cosmetics | `catalog.read` (T0) · `item.retire` (T2) · `designer.grant` (T2) |
| payment | `intent.read` (T0) · `refund.retry` (T2) · `refund.create` (T3) · `refund.manual_settle` (T3) · `deadletter.replay` (T2) |
| subscription | `billing.read` (T0) · `override.grant` (T3, ví dụ tặng hoặc gia hạn gói) |
| ai.* | `usage.read` (T0) · `budget.adjust` (T2) · `policy.edit` (T3) · `provider.toggle` (T2) · `emergency.stop` (T2, đường khẩn cấp §9.5) · `lens.disable` (T2) · `lens.audit.read` (T0) · `interpreter.disable` (T2) · `voicememory.disable` (T2) |
| platform | `health.read` (T0) · `config.read` (T0) · `config.edit` (T3) · `queue.read` (T0) |
| audit | `audit.read` (T0) · `audit.export` (T3) |
| case | `case.read` (T0) · `case.manage` (T1) · `case.assign` (T1) |
| governance | `approval.decide.<domain>` (duyệt yêu cầu T3 của miền đó) · `breakglass.request` · `breakglass.approve` |

### 5.3 Ma trận vai trò (ứng viên)

Ký hiệu: R = đọc, W = làm được (T1/T2), A = làm được nhưng cần phê duyệt (T3), ✓ = được duyệt yêu cầu của người khác, — = không có quyền.

| Khu vực | SUPPORT | TRUST_SAFETY | BILLING_OPS | COMMERCE_OPS | AI_OPS | PLATFORM_OPS | SECURITY_AUDITOR | PLATFORM_ADMIN |
|---|---|---|---|---|---|---|---|---|
| Người dùng (đọc, email che) | R | R | R | R | — | — | R | R |
| Thu hồi phiên người dùng | W | W | — | — | — | — | — | — |
| Đình chỉ / mở lại tài khoản | — | W | — | — | — | — | — | — |
| Vô hiệu tài khoản | — | A ✓ | — | — | — | — | — | — |
| Community: gỡ / khôi phục | — | W | — | — | — | — | — | — |
| Báo cáo và bằng chứng | R | R W | — | — | — | — | — | — |
| Gỡ tin nhắn | — | W | — | — | — | — | — | — |
| Live: kết thúc, ngắt voice | — | W | — | — | — | — | — | — |
| Glint, discovery | — | W | — | — | — | — | — | — |
| Thanh toán, hoàn tiền | R | — | R W A ✓ | — | — | — | R | — |
| Ghi đè gói | — | — | A ✓ | — | — | — | — | — |
| Ví, quà, đối soát | R | — | R | R A ✓ | — | — | R | — |
| Catalog cosmetics, designer | — | — | — | W | — | — | — | — |
| AI: dùng, ngân sách, provider, khẩn cấp | — | — | — | — | R W | — | R | — |
| AI: chính sách model | — | — | — | — | A ✓ | — | — | — |
| Lens, Interpreter, Voice Memory | — | — | — | — | R W | — | R | — |
| System Health, hàng đợi | R | — | — | — | R | R | R | R |
| Cấu hình runtime | — | — | — | — | — | A ✓ | R | — |
| Replay dead letter | — | — | W | — | — | W | — | — |
| Case, inbox | R W | R W | R W | R W | R W | R W | R | R |
| Staff, vai trò, MFA | — | — | — | — | — | — | R | W A ✓ |
| Audit (mọi miền) | miền mình | miền mình | miền mình | miền mình | miền mình | miền mình | R | R |
| Xuất audit | — | — | — | — | — | — | A | ✓ |
| Break-glass | — | xin | — | — | — | — | (được thông báo) | ✓ |

- Người duyệt (✓) yêu cầu T3 của một miền là người có `approval.decide.<domain>`, thường là lead của miền đó, và khác người xin.
- `SECURITY_AUDITOR` không có quyền ghi nào, kể cả quyền duyệt, để giữ tính độc lập.

---

## 6. Xác thực staff và phiên ops

### 6.1 Dữ liệu trong Identity (ứng viên, schema `identity`)

| Bảng | Nội dung |
|---|---|
| `staff_accounts` | id (UUIDv7), email (unique, chuẩn hoá), display_name, status `INVITED\|ACTIVE\|SUSPENDED\|DISABLED`, `user_profile_id` tuỳ chọn (liên kết tài khoản người dùng để chặn thao tác lên chính mình, D6), version |
| `staff_credentials` | Hash mật khẩu argon2id (qua `localauth.Hasher`), password_changed_at |
| `staff_mfa_factors` | Loại `WEBAUTHN\|TOTP`, public key hoặc secret TOTP được mã hoá bằng khoá ngoài repo, nhãn, last_used_at |
| `staff_recovery_codes` | Chỉ lưu SHA-256, dùng một lần |
| `staff_role_assignments` | staff_id, role, scope, granted_by, approval_id, expires_at, revoked_at |
| `ops_sessions` | id (`sid`), staff_id, created_at, last_seen_at, `mfa_at`, `amr`, ip_hash, ua_hash, revoked_at, revoke_reason, perm_version |
| `ops_approvals` | §7.3 |
| `breakglass_grants` | §8.3 |
| `ops_audit` | Append-only, cùng transaction, giữ 365 ngày: đăng nhập staff, MFA, gán quyền, phiên, phê duyệt, và thao tác của operator lên tài khoản người dùng |

### 6.2 Luồng

1. **Đăng nhập.**
   - Email và mật khẩu, rồi MFA. Phase 1: TOTP (RFC 6238) và recovery code. Phase 4: thêm WebAuthn (cần trình duyệt); khi đã đăng ký thì WebAuthn là cách mặc định, TOTP là dự phòng.
   - Identity tạo `ops_session` và trả về một **handle phiên opaque**. Ops BFF lưu handle này trong cookie `__Host-ops_sid`.
   - Không có JWT trong cookie và không có token nào trong JavaScript của trình duyệt.
2. **Token ops.** BFF đổi handle lấy token ops, sống 5 phút, giữ trong bộ nhớ server. Claims gồm:
   - `iss=https://auth.glitch.local/ops`, `aud=glitch-ops`, `client_id=glitch-ops`, `token_use=ops_access`;
   - `sub` (staff_id), `sid`, `roles`, `perm_ver`;
   - `auth_time`, `amr` (ví dụ `["pwd","hwk"]`), `acr`, `jti`.
   - Service người dùng từ chối loại token này vì `token_use` khác. Route `/ops` từ chối token người dùng.
3. **Step-up.** Thao tác T2 và T3 cần `mfa_at` trong vòng 5 phút (ứng viên). Nếu cũ hơn, UI hiện prompt WebAuthn, Identity cập nhật `mfa_at` rồi thao tác chạy tiếp.
4. **Kiểm quyền theo thời điểm hiện tại.**
   - BFF kiểm phiên ở mỗi request.
   - Service xác minh token cho mọi request.
   - Riêng thao tác ghi, service gọi `POST /internal/v1/ops/introspect` (phiên còn sống, quyền hiện tại, `mfa_at`, grant break-glass, phê duyệt). Kết quả cache tối đa 10 giây. Identity không trả lời thì từ chối.
5. **Thu hồi.**
   - Staff tự đăng xuất, admin thu hồi, đổi vai trò hay đổi trạng thái staff đều đặt `revoked_at`.
   - BFF chặn ngay lập tức. Thao tác ghi ở service bị chặn sau tối đa 10 giây. Thao tác đọc tối đa 5 phút, tức thời hạn token.
6. **Thời hạn phiên.** Rảnh 30 phút thì hết; tối đa 10 giờ (ứng viên). Đổi mật khẩu, reset MFA hay bị đình chỉ thì thu hồi mọi phiên.
7. **Khởi tạo.** `identity-cli staff bootstrap`, do owner chạy trên DB local, tạo được `PLATFORM_ADMIN` chỉ khi đang có ít hơn 2 admin còn hoạt động. Từ admin thứ hai trở đi, mọi lần gán vai trò đều cần người duyệt. Không có admin mặc định, không có route tự cấp quyền.

### 6.3 Trạng thái

```
StaffAccount:   INVITED → ACTIVE ⇄ SUSPENDED → DISABLED            (DISABLED là trạng thái cuối)
OpsSession:     ACTIVE → {IDLE_EXPIRED | EXPIRED | REVOKED}
RoleAssignment: PENDING_APPROVAL → ACTIVE → {EXPIRED | REVOKED};  PENDING_APPROVAL → REJECTED
```

---

## 7. Audit và phê duyệt

### 7.1 Audit theo miền

Mỗi service ghi hành động của operator vào bảng audit của chính nó, cùng transaction với thay đổi. Service đã có bảng audit thì mở rộng bằng migration mới; service chưa có thì tạo `<svc>.ops_audit`. Các trường bắt buộc (theo §6 của owner):

| Trường | Ghi chú |
|---|---|
| `id`, `at` | UUIDv7, giờ của DB |
| `actor_type` | Thêm giá trị `OPERATOR` (ví dụ `lens.audit_events` hiện chỉ có `USER\|SYSTEM`, sẽ cần migration) |
| `actor_id`, `ops_session_id` | Lấy từ token ops đã xác minh, không bao giờ từ body |
| `action`, `target_type`, `target_id` | Tên thao tác trong danh mục, tham chiếu đích |
| `reason_code`, `reason_note` | Mã lý do bắt buộc. Ghi chú tối đa 500 ký tự, không chứa dữ liệu cá nhân |
| `case_id`, `approval_id`, `breakglass_id` | Khi có |
| `request_id`, `correlation_id` | Từ ngữ cảnh telemetry |
| `policy_version` | Phiên bản `permissions.yaml` dùng để quyết định |
| `outcome` | `SUCCEEDED\|DENIED\|FAILED`. Dòng `DENIED` ghi trong transaction riêng, vì thay đổi không xảy ra |
| `details` | Danh sách khoá cho phép theo từng thao tác, không có nội dung riêng tư |

- **Giữ 365 ngày** cho dòng `OPERATOR` (owner chốt). Bảng nào đã có retention ngắn hơn cho dòng `USER`/`SYSTEM` (ví dụ Lens 30 ngày) thì trigger tính hạn theo `actor_type`.
- **Các lần đọc nhạy cảm cũng được audit:** lộ PII, đọc bằng chứng báo cáo, mọi lần đọc trong break-glass, xuất audit.
- **Sau này:** service phát event `audit.ops.*` qua outbox vào một kho tìm kiếm tập trung chỉ đọc (security-audit §1). Kho này có thể là Elasticsearch, nhưng chỉ làm bản chiếu; bảng của từng miền vẫn là nguồn sự thật.

### 7.2 Mức rủi ro quyết định cơ chế

| Mức | Ví dụ | Yêu cầu |
|---|---|---|
| T0 | Xem trang, danh sách | Có quyền đọc |
| T1 | Nhận case, đóng báo cáo không vi phạm | Có quyền và mã lý do |
| T2 | Đình chỉ tài khoản, gỡ community, thu hồi phiên, tắt Lens cho một community, dừng AI khẩn cấp | Có quyền, mã lý do, step-up MFA, idempotency key |
| T3 | Hoàn tiền thủ công, vô hiệu tài khoản, gán `PLATFORM_ADMIN`, đổi chính sách model, sửa cấu hình runtime, xuất audit, thao tác hàng loạt trên N đối tượng (ngưỡng ở D4) | Như T2, cộng **phê duyệt bốn mắt** và gõ để xác nhận |

### 7.3 Phê duyệt (Identity giữ dữ liệu quản trị, không giữ dữ liệu nghiệp vụ)

```
ApprovalRequest: PENDING → {APPROVED | REJECTED | EXPIRED | CANCELLED};  APPROVED → EXECUTING → {EXECUTED | EXECUTION_FAILED};  APPROVED → EXPIRED
```

- **Yêu cầu** gồm: `domain`, `action`, `target_ref`, `params_hash` (SHA-256 của tham số đã chuẩn hoá), `requester_id`, `reason_code`, `case_id`, `expires_at` (mặc định 24 giờ).
- **Người duyệt** phải có `approval.decide.<domain>`, khác người xin, và qua step-up.
- **Thực thi do chính service chủ miền làm.**
  - Service nhận `X-Glitch-Approval-Id`, rồi introspect để kiểm: đã APPROVED, đúng action, target và `params_hash`, đúng người xin, chưa dùng, chưa hết hạn.
  - Service chạy thao tác cùng audit trong một transaction, rồi báo Identity đánh dấu EXECUTED. Bước báo là idempotent, kèm audit id.
  - Nếu bước báo lỗi, một reconciler kiểm audit của miền rồi sửa trạng thái.
- **Đường khẩn cấp:**
  - Một số thao tác T2 dừng sự cố (`ai.*.emergency.stop`, `live.terminate`) không cần chờ duyệt. Đổi lại chúng bắt buộc tạo một review sau sự cố trong Inbox và bật alert ngay.
  - Không có đường khẩn cấp cho thao tác T3 liên quan tiền hay quyền.

---

## 8. Quyền riêng tư

### 8.1 Mặc định đóng

Ops không bao giờ thấy những thứ sau:
- tin nhắn riêng và DM, âm thanh voice;
- câu hỏi gửi Lens, nội dung repo riêng đã kết nối;
- transcript của Voice Memory;
- token và hash mật khẩu.

Ngoài ra không có mạo danh người dùng, không có "xem như người dùng", không có SQL tuỳ ý và không có shell hạ tầng.

### 8.2 Bằng chứng báo cáo

- **Snapshot khi có báo cáo.** Khi người dùng báo cáo một tin, Messaging chụp **snapshot bằng chứng**: nội dung và metadata của tin đó, kèm tối đa N tin xung quanh trong kênh công khai của community. Snapshot lưu vào `messaging.report_evidence`.
  - Snapshot không phụ thuộc việc tin bị xoá sau đó. Cần đổi FK `ON DELETE CASCADE` bằng migration mới.
  - Thời gian giữ snapshot theo chính sách D9.
- **Ai được xem.** T&S có `report.read` xem được bằng chứng. Mỗi lần mở được audit.
- **Bảo vệ người duyệt.** Ảnh và video mặc định bị làm mờ và chuyển xám; người duyệt bấm vào để xem rõ. Cài đặt này **không** đổi được ngay trong màn hàng đợi (§9.6).

### 8.3 Break-glass

```
BreakGlassGrant: REQUESTED → {APPROVED | REJECTED | EXPIRED};  APPROVED → ACTIVE → {EXPIRED | REVOKED}
```

- **Yêu cầu khi xin:** mã case, lý do (mã và ghi chú), phạm vi hẹp (ví dụ một hội thoại trong một khoảng thời gian), thời hạn mong muốn (tối đa 4 giờ), và step-up.
- **Duyệt:** một `PLATFORM_ADMIN` khác người xin, qua step-up. `SECURITY_AUDITOR` được thông báo tự động. Có alert (§12).
- **Khi đang dùng:**
  - Service chủ miền kiểm grant qua introspection mỗi lần đọc và ghi audit cho từng lần đọc.
  - UI hiện dải màu cảnh báo cùng đồng hồ đếm ngược.
  - Hết giờ thì grant tự đóng.
- **Có báo cho người dùng sau đó không** do owner quyết (D3).

### 8.4 Che dữ liệu cá nhân

- Email và số điện thoại hiện dạng che, ví dụ `t•••@g•••.com`.
- Nút "Hiện" cần quyền `user.pii.reveal`, hỏi lý do, chỉ mở một trường mỗi lần, và hiện trong 60 giây.
- Mỗi lần hiện được audit. Không có nút hiện hàng loạt.

---

## 9. Thiết kế UI/UX

### 9.1 Nghiên cứu và bài học áp dụng

| Nguồn | Mẫu thiết kế | Áp dụng cho GLITCH |
|---|---|---|
| Shopify Polaris: resource index, index table | Trang danh sách toàn chiều rộng; tìm kiếm, bộ lọc, chọn nhiều để thao tác hàng loạt; hành động trên dòng hiện khi hover; phân trang | Mẫu "Index" cho Users, Communities, Reports, Payments… |
| IBM Carbon: data table, filtering | Thanh batch action hiện khi chọn dòng; ô chọn tất cả có ba trạng thái; tối đa 5 hành động trên toolbar, còn lại cho vào menu tràn; lọc theo lô khi dữ liệu trả về chậm | Toolbar của bảng, batch bar, lọc theo lô cho truy vấn nặng (audit, thanh toán) |
| GitHub Primer: confirmation dialog, delete pattern | Ma sát tương xứng mức ảnh hưởng: không hỏi lại với thao tác đảo ngược được, dialog với thao tác trên một tài nguyên, gõ để xác nhận khi không đảo ngược được và ảnh hưởng rộng. Nút ghi rõ hành động. Focus mặc định ở nút Huỷ. Ưu tiên cho hoàn tác thay vì hỏi lại | Dialog hành động theo mức rủi ro (§9.5) |
| Stripe Dashboard và Workbench | Tìm theo ID; trang đối tượng có các đối tượng liên quan, log và event; truy vấn tìm kiếm nằm trong URL để đánh dấu và chia sẻ | Trang chi tiết 360 có tab Activity và Related. Mọi bộ lọc nằm trong URL |
| Okta System Log | Khoảng thời gian, bộ lọc có cấu trúc (bằng, chứa, bắt đầu bằng, có mặt), bấm vào actor hoặc target để thêm bộ lọc, lưu truy vấn | Audit Explorer |
| Twitch Mod View | Màn hình gồm các widget di chuyển và đổi kích thước được, khoá bố cục; hàng đợi AutoMod duyệt hoặc từ chối nhanh; nhật ký hành động của các mod để phối hợp | Không gian làm việc của T&S, hàng đợi báo cáo, luồng "ai vừa làm gì" |
| ROOST Coop review console, Moderation API (wellness) | Mặc định chuyển xám và tắt tiếng video, mức làm mờ; cài đặt bảo vệ không chỉnh được ngay trong hàng đợi | Bảo vệ người duyệt nội dung (§9.6) |
| Teleport Access Requests | Hộp "Cần duyệt", thông báo qua chat, duyệt hai người, chặn tự duyệt, quyền có thời hạn, giờ bắt đầu | Phê duyệt và break-glass |
| LaunchDarkly (kill switch, flag approvals) | Kill switch là cờ boolean lâu dài, mặc định an toàn khi mất kết nối; đổi cờ ở môi trường quan trọng cần phê duyệt | Cấu hình runtime và công tắc khẩn cấp AI |
| Microsoft 365 Service health | Tổng quan dịch vụ kèm sự cố đang mở, lịch sử sự cố, trung tâm thông báo tách riêng cho thay đổi có kế hoạch | System Health |
| Lookout, Squiz, tray.ai (che PII) | Che mặc định; chỉ vai trò được phép mới hiện; mỗi lần hiện được audit; hiện từng mục, có giới hạn thời gian | §8.4 |
| Command palette (Linear, Superhuman, Primer, WAI-ARIA combobox) | Ctrl+K mở và đóng; một nơi duy nhất cho mọi lệnh; kết quả lọc theo quyền; điều hướng bằng phím mũi tên | Tìm kiếm toàn cục và nhảy nhanh |
| Mô hình case (ServiceNow, Datadog Case Management) | Tách trạng thái tương tác và trạng thái case; trạng thái triage riêng; đồng hồ SLA có tạm dừng; log sự kiện append-only | Operations Inbox và Support Center |
| Bài viết về hỗ trợ khách hàng và mạo danh (WorkOS, Ory, tray.ai) | Bốn phần: tìm kiếm, bản ghi 360, thao tác có tên, nhật ký thao tác. Cấp quyền thay cho mạo danh | Nguyên tắc 3 ở §3, không mạo danh |

### 9.2 Bố cục và điều hướng

```
┌──────────────────────────────────────────────────────────────────────────────┐
│ ▌LOCAL▐  GLITCH Ops   [ Ctrl+K  Tìm user, community, mã thanh toán… ]  ⏱ 27′  🔒MFA  Linh ▾ │
├───────────────┬──────────────────────────────────────────────────────────────┤
│ Không gian    │  Users › 0193…9c01                                            │
│  Tổng quan    │  ┌ Page header: tên, huy hiệu trạng thái, thao tác chính ┐  │
│  Inbox (12)   │  │                                                         │  │
│ Đối tượng     │  │  Tabs: Tổng quan | Hoạt động | Liên quan | Audit       │  │
│  Users        │  │                                                         │  │
│  Communities  │  │  Nội dung chính                    │ Cột phải: case,   │  │
│ Nghiệp vụ     │  │                                    │ thao tác nhanh,    │  │
│  Trust&Safety │  │                                    │ cảnh báo           │  │
│  Support      │  └─────────────────────────────────────────────────────────┘  │
│  Live & Media │                                                              │
│  Commerce     │                                                              │
│  Billing      │                                                              │
│  Discovery    │                                                              │
│  AI Control   │                                                              │
│ Nền tảng      │                                                              │
│  Health       │                                                              │
│  Config       │                                                              │
│  Staff        │                                                              │
│  Audit        │                                                              │
└───────────────┴──────────────────────────────────────────────────────────────┘
```

- **Dải môi trường** luôn hiện: `LOCAL` xám, `DEV` xanh, `PROD` đỏ. Biểu tượng trình duyệt (favicon) đổi màu theo.
- **Sidebar theo quyền.** Mục không có quyền đọc bị ẩn. Nếu người dùng gõ URL thẳng thì server trả 403 và trang hiện thông báo rõ ràng.
- **Top bar:** command palette, đồng hồ phiên (thời gian còn lại trước khi hết do rảnh), chỉ báo MFA gần nhất (step-up còn hiệu lực hay không), menu staff (MFA, phiên, ngôn ngữ, giao diện sáng/tối, mật độ hiển thị).
- **Command palette (Ctrl+K):**
  - Tìm theo id, handle, email (kết quả hiện dạng che), slug của community, mã thanh toán.
  - Nhảy tới trang; chạy thao tác có tên.
  - Kết quả lọc theo quyền.
  - Phím tắt `g` rồi `u` mở Users, `g` rồi `i` mở Inbox.
  - Hành vi theo chuẩn WAI-ARIA combobox.
- **URL là trạng thái:** bộ lọc, sắp xếp, tab, khoảng thời gian, case đang mở đều nằm trong URL để chia sẻ và đánh dấu.

### 9.3 Mẫu trang

| Mẫu | Thành phần | Dùng ở |
|---|---|---|
| **Index** | Thanh lọc (chip bộ lọc, tìm kiếm, khoảng thời gian), view đã lưu (cá nhân và cả nhóm), bảng (chọn cột, mật độ, sắp xếp phía server), phân trang keyset, batch bar tối đa 5 hành động, menu tràn trên dòng, trạng thái rỗng, lỗi và đang tải | Users, Communities, Reports, Cases, Payments, Refunds, Lives, Glints, Staff |
| **Detail 360** | Header (tên, id có nút sao chép, huy hiệu trạng thái, 3–5 thông tin chính, thao tác chính kèm menu tràn); tab Tổng quan, Hoạt động (timeline gộp từ các miền), Liên quan, Audit; cột phải (case, cảnh báo rủi ro, thao tác nhanh) | User, Community, Payment intent, Live, Staff |
| **Queue / Triage** | Chia đôi: danh sách bên trái (ưu tiên, đồng hồ SLA, người nhận) và chi tiết bên phải (bằng chứng, ngữ cảnh, quyết định). Phím `j`/`k` di chuyển, `c` nhận việc, `a`/`d` duyệt/bác, `e` leo thang. Quyết định hàng loạt có xem trước | Inbox, Reports, Approvals, Refund thất bại |
| **Dashboard** | Ô số liệu, biểu đồ nhỏ (sparkline), danh sách cảnh báo, chọn khoảng thời gian. Mỗi panel tự tải; một panel lỗi không làm trống cả trang | Overview, System Health, AI usage |
| **Config / Policy form** | Giá trị hiện tại, giá trị mới, **diff trước khi lưu**, phiên bản, ai sửa gần nhất, nút "Gửi duyệt" thay cho "Lưu" khi là T3, lịch sử và khôi phục phiên bản cũ (chính là một thay đổi mới) | Configuration, AI policies, Budgets |
| **Audit Explorer** | Khoảng thời gian (mặc định 7 ngày), bộ lọc có cấu trúc (actor, action, target, outcome, miền, case), bấm một giá trị để thêm bộ lọc, truy vấn đã lưu, chi tiết một sự kiện đã che PII, xuất file (T3, cần duyệt) | Audit & Security |

### 9.4 Thiết kế thao tác

Thao tác luôn có tên, không có màn sửa trường tuỳ ý. Dialog của thao tác có:
1. Tiêu đề là động từ cùng đối tượng, ví dụ "Đình chỉ tài khoản @linh".
2. **Chuyện gì sẽ xảy ra:** hậu quả cụ thể (ví dụ "Đăng xuất 3 phiên, ngắt realtime, chặn đăng nhập") và số đối tượng bị ảnh hưởng.
3. **Đảo ngược được không** và bằng cách nào.
4. **Mã lý do** chọn từ danh sách theo miền, kèm ghi chú.
5. **Case liên kết:** bắt buộc với T3, khuyến nghị với T2.
6. **Step-up** chạy ngay trong dialog nếu MFA đã cũ.
7. Nút chính ghi rõ hành động và có màu nguy hiểm khi phù hợp. Focus mặc định ở **Huỷ**.
8. Với T3: gõ tên hoặc id đối tượng để xác nhận, và nút đổi thành **"Gửi yêu cầu duyệt"**.
9. Sau khi xong: toast hiện mã audit, và có nút **Hoàn tác** khi thao tác đảo ngược được.

Thao tác hàng loạt luôn **xem trước** danh sách đối tượng. Từ ngưỡng N (D4) trở lên thì thao tác chuyển thành T3.

### 9.5 Mức rủi ro trên UI

| Mức | Xác nhận | Màu và biểu tượng |
|---|---|---|
| T0 | Không cần | Không có |
| T1 | Không hỏi lại; có hoàn tác khi được | Trung tính |
| T2 | Dialog có lý do và step-up | Cảnh báo |
| T3 | Dialog, gõ để xác nhận, phê duyệt | Nguy hiểm, kèm huy hiệu "Cần 2 người" |
| Khẩn cấp (T2 dừng sự cố) | Dialog, step-up; tự tạo review sau sự cố | Nguy hiểm, kèm huy hiệu "Khẩn cấp" |

### 9.6 Hiển thị dữ liệu và bảo vệ người duyệt

- Trường nhạy cảm có huy hiệu "Nhạy cảm" và dạng che (§8.4). Không bao giờ hiện token, hash hay secret; cấu hình chỉ hiện "đã đặt / chưa đặt".
- **JSON inspector** hiện dữ liệu đã che, dùng cho kỹ sư khi hỗ trợ, và chỉ hiện khi có quyền đọc của miền đó.
- **Bảo vệ người duyệt:**
  - Ảnh và video trong bằng chứng mặc định bị làm mờ, chuyển xám, tắt tiếng; bấm giữ để xem.
  - Cài đặt bảo vệ nằm ở trang cá nhân. Lead của nhóm đặt mặc định cho nhóm. Không đổi được ngay trong hàng đợi.
- Thời gian hiện ở giờ địa phương kèm UTC khi hover. Số tiền hiện đơn vị nhỏ nhất đã định dạng, kèm loại tiền.

### 9.7 Design system

- **Tách `libs/ts/ui`** (package workspace mới) từ `apps/web`. Gồm:
  - token trong `globals.css` (`--glitch-*`, font Manrope, Syne, Geist Mono);
  - primitive base-nova: button, dialog, sheet, tabs, select, tooltip, popover, dropdown-menu, input, badge, card, skeleton, scroll-area, checkbox, switch…
  - `apps/web` chuyển sang import từ thư viện này, và làm thành một commit riêng không đổi giao diện.
- **Theme ops:** cùng token nhưng **mật độ cao hơn**. Dòng bảng 36px (gọn) hoặc 44px (thường), chữ thân 13–14px, nền trung tính ít hiệu ứng. Không dùng hiệu ứng trang trí của landing (spotlight, comet-card…).
- **Màu trạng thái** dành riêng: thành công, cảnh báo, nghiêm trọng, nguy hiểm. Luôn đi kèm biểu tượng và chữ, không chỉ dựa vào màu. Biểu đồ theo quy tắc dataviz: một trục, palette đã kiểm, sáng và tối.
- **Component mới trong `libs/ts/ui/ops`:** DataTable (headless, dựa trên `@tanstack/react-table` hoặc tự làm, quyết ở Phase 4 sau khi review phụ thuộc), FilterBar, SavedViews, CommandPalette (base-ui Dialog và Combobox, không thêm `cmdk`), PageHeader, EntityHeader, DescriptionList, Timeline, StatusBadge, StatTile, Sparkline (SVG), ActionDialog (theo mức rủi ro), ReasonPicker, StepUpPrompt, ApprovalBanner, BreakGlassBanner, MaskedField, JsonInspector, EnvironmentBanner, EmptyState, ErrorState.
- **Ngôn ngữ:** mọi chuỗi qua i18n en/vi, kiểm khớp bằng test như `apps/web`.
- **Truy cập:** WCAG 2.2 AA, dùng được hoàn toàn bằng bàn phím, focus luôn thấy rõ, dùng `aria-live` cho kết quả thao tác, kiểm bằng axe trong test.
- **Màn hình:** thiết kế cho desktop trước (từ 1280px). Tablet đọc được. Điện thoại chỉ để **đọc và duyệt** (duyệt yêu cầu và break-glass bằng WebAuthn trên điện thoại).

### 9.8 Đặc tả 15 khu vực

Mỗi khu vực gồm: route ứng viên, nguồn dữ liệu (service chủ), các view, các thao tác (mức rủi ro).

1. **Overview Dashboard** (`/`)
   - Ô số liệu: case mở, báo cáo chờ, yêu cầu duyệt chờ, refund thất bại, alert đang kêu, break-glass đang mở, chi tiêu AI tháng này so với hạn mức.
   - "Việc của tôi". Danh sách alert lấy từ Alertmanager (chỉ nhãn).
   - Panel nào lỗi thì hiện lỗi riêng ở panel đó.
2. **Operations Inbox** (`/inbox`)
   - Gom việc từ các miền: báo cáo mở (Messaging), yêu cầu duyệt và break-glass (Identity), refund FAILED và dead letter (Payment), chênh lệch đối soát (Commerce), purge quá hạn (Lens), cùng case (khi Support có).
   - Mẫu Queue: nhận, giao, lọc theo miền. Mỗi mục mở trang của miền đó.
3. **Users** (`/users`, `/users/[id]`)
   - Nguồn: Identity (hồ sơ, trạng thái, phiên), Community (danh sách community), Subscription (gói), Commerce (ví), Messaging (số báo cáo liên quan).
   - Thao tác: thu hồi phiên (T2), đình chỉ hoặc mở lại (T2), vô hiệu (T3), hiện PII (T2).
4. **Communities** (`/communities`, `/communities/[id]`)
   - Nguồn: Community (metadata, owner, số thành viên, discovery, audit chính sách truy cập), Subscription, cài đặt AI.
   - Thao tác: gỡ hoặc khôi phục (T2), tắt AI (T2), gỡ khỏi discovery (T2).
5. **Trust & Safety** (`/trust-safety/reports`, `/trust-safety/enforcement`)
   - Hàng đợi báo cáo có bằng chứng và bảo vệ người duyệt.
   - Lịch sử xử lý (kiểu "Mod Actions" của Twitch).
   - Thao tác: gỡ tin (T2), đình chỉ người dùng (T2), gỡ community (T2), xin break-glass.
6. **Support Center** (`/support/cases`)
   - Case gồm trạng thái `NEW → TRIAGE → IN_PROGRESS ⇄ WAITING → RESOLVED → CLOSED`, ghi chú nội bộ, liên kết đối tượng, SLA.
   - Cần một owner cho dữ liệu case (D7).
7. **Live & Media** (`/live`)
   - Nguồn: Broadcast (trạng thái live), Media (phiên voice, chỗ phát), Realtime (thống kê nội bộ).
   - Thao tác: kết thúc live (T2, khẩn cấp), ngắt người dùng khỏi voice (T2).
8. **Commerce** (`/commerce`)
   - Nguồn: Commerce (ví, quà, đối soát), Cosmetics (catalog, designer).
   - Thao tác: hoàn quà (T3), ngừng bán vật phẩm (T2), cấp quyền designer (T2).
9. **Billing & Payments** (`/billing`)
   - Nguồn: Subscription (gói, hoá đơn, lịch sử chuyển trạng thái), Payment (intent, refund, dead letter).
   - Thao tác: thử lại refund (T2), tạo refund (T3), settle thủ công (T3), replay dead letter (T2), ghi đè gói (T3).
   - **Chỉ bật sau Phase 2.**
10. **Discovery & Content** (`/discovery`, `/content`)
    - Nguồn: danh sách discovery của Community, Glint của Publishing (cách ly và transcode).
    - Thao tác: gỡ khỏi discovery (T2), gỡ Glint (T2).
11. **AI Control Center** (`/ai`): chi tiết ở §11.
12. **System Health** (`/health`)
    - Chỉ đọc: tình trạng SLO theo service, alert đang kêu, độ sâu hàng đợi (outbox, đếm DLQ), trạng thái phụ thuộc.
    - Lấy qua allowlist query PromQL trong ops BFF. Prometheus không trả lời thì hiện "không rõ", không bao giờ hiện xanh.
    - Có liên kết sang Grafana cho kỹ sư.
13. **Configuration** (`/config`)
    - Cờ runtime và giới hạn **do từng service sở hữu** (`<svc>.runtime_flags`, có phiên bản và audit).
    - Form có diff. T3 cần duyệt.
    - Secret chỉ hiện "đã đặt / chưa đặt".
14. **Staff & Access** (`/staff`, `/access/approvals`, `/access/break-glass`)
    - Staff, vai trò, phiên, MFA, yêu cầu duyệt, grant break-glass, hộp "Cần duyệt".
    - Thao tác: mời staff (T3), gán vai trò (T3), reset MFA (T3), thu hồi phiên staff (T2).
15. **Audit & Security** (`/audit`, `/security`)
    - Audit Explorer gom theo từng miền mà người xem có quyền đọc.
    - Đăng nhập của staff, đăng nhập lỗi, dùng break-glass, xuất audit (T3).

---

## 10. Hợp đồng API (ứng viên)

**Quy ước chung cho `/ops/v1/*`:**
- Bearer là token ops. Thao tác ghi có thêm các header `Idempotency-Key`, `X-Glitch-Ops-Reason: <code>`, `X-Glitch-Ops-Note` (tối đa 500 ký tự), `X-Glitch-Case-Id`, `X-Glitch-Approval-Id`, `X-Glitch-Breakglass-Id`, và `If-Match` khi có phiên bản.
- Mã lỗi: `401` (token), `403 permission_denied`, `403 step_up_required`, `403 approval_required` (trả kèm `approval_template`), `409 conflict`, `412 version_mismatch`, `503 authority_unavailable`.
- Danh sách phân trang keyset theo `cursor`.

| Service | Route (ứng viên) | Quyền / mức |
|---|---|---|
| Identity | `POST /ops/auth/login`, `/ops/auth/mfa/{webauthn,totp}/verify`, `/ops/auth/step-up`, `/ops/auth/token`, `/ops/auth/logout` (chỉ ops BFF gọi, kèm internal key của BFF) | Không áp dụng |
| Identity | `GET /ops/v1/staff`, `POST /ops/v1/staff/invite`, `POST /ops/v1/staff/{id}/roles`, `POST /ops/v1/staff/{id}/mfa/reset`, `GET/DELETE /ops/v1/staff/{id}/sessions` | `staff.*`, `role.assign` (T3) |
| Identity | `GET/POST /ops/v1/approvals`, `POST /ops/v1/approvals/{id}/decision`, `GET/POST /ops/v1/breakglass`, `POST /ops/v1/breakglass/{id}/decision` | governance |
| Identity | `POST /internal/v1/ops/introspect` (service gọi, dùng internal key) | Không áp dụng |
| Identity | `GET /ops/v1/users/{id}`, `GET /ops/v1/users?q=`, `POST /ops/v1/users/{id}/suspend\|unsuspend\|disable`, `POST /ops/v1/users/{id}/sessions/revoke`, `POST /ops/v1/users/{id}/pii/reveal` | `user.*` |
| Community | `GET /ops/v1/communities`, `GET /ops/v1/communities/{id}`, `POST /ops/v1/communities/{id}/takedown\|restore\|ai-disable\|delist` | `community.*` |
| Messaging | `GET /ops/v1/reports`, `GET /ops/v1/reports/{id}` (bằng chứng), `POST /ops/v1/reports/{id}/resolve`, `POST /ops/v1/messages/{id}/remove` | `messaging.*` |
| Payment | `GET /ops/v1/intents`, `GET /ops/v1/intents/{id}`, `POST /ops/v1/intents/{id}/refunds`, `POST /ops/v1/refunds/{id}/retry\|manual-settle`, `GET/POST /ops/v1/dead-letters[/replay]` | `payment.*` |
| Commerce | `GET /ops/v1/wallets/{user}`, `POST /ops/v1/gift-sends/{id}/refund`, `GET /ops/v1/reconciliation` | `commerce.*` |
| Subscription | `GET /ops/v1/subscriptions`, `POST /ops/v1/subscriptions/{id}/override` | `subscription.*` |
| Cosmetics | `GET /ops/v1/catalog`, `POST /ops/v1/items/{id}/retire`, `POST /ops/v1/designers` | `cosmetics.*` |
| Broadcast / Media | `GET /ops/v1/lives`, `POST /ops/v1/lives/{id}/terminate`, `POST /ops/v1/voice/{channel}/disconnect` | `live.*`, `voice.*` |
| Publishing | `GET /ops/v1/glints`, `POST /ops/v1/glints/{id}/takedown` | `glint.*` |
| Dịch vụ AI | `GET /ops/v1/ai/profiles`, `GET /ops/v1/ai/usage`, `PUT /ops/v1/ai/budgets/{community}`, `POST /ops/v1/ai/emergency-stop`, cùng route riêng của từng service: Lens `/ops/v1/lens/communities/{id}/disable`, `/ops/v1/lens/audit` | `ai.*` |
| Mọi service | `GET /ops/v1/config`, `PUT /ops/v1/config/{key}` | `platform.config.*` |

Mỗi route mới đi kèm contract trong `contracts/ops/<svc>-ops.md` trước khi code, cùng một dòng trong `current-repository-map.md`.

---

## 11. AI Control Center

| Năng lực | Hiện có | Kế hoạch |
|---|---|---|
| Danh sách provider | YAML tĩnh × 6 service | Phase 8a: `/ops/v1/ai/profiles` chỉ đọc. Phase 8b: chuyển profile sang bảng runtime của từng service (có phiên bản và audit); sửa là T3 |
| Chính sách model | Rải trong YAML và code (ví dụ Q4: kênh riêng tư chỉ dùng model local) | Bảng chính sách theo task trong từng service: task → profile được phép, cloud có được dùng cho dữ liệu riêng tư không. **Luật quyền riêng tư (local-only cho dữ liệu riêng tư) là bất biến trong code; UI không tắt được** |
| Thống kê dùng | Metric và bộ đếm Redis | Sổ cái theo service (`<svc>.ai_usage_daily`: community, task, provider, token, chi phí ước tính), tổng hợp theo ngày từ outbox hoặc hook trong `glitch_ai`. UI có biểu đồ theo community, task và provider |
| Giữ chỗ ngân sách nguyên tử | IMPLEMENTED (Redis Lua) | Ghi đè hạn mức theo community lưu bền trong service, nạp vào cấu hình của `glitch_ai.guard.budget`. `ai.budget.adjust` là T2; tăng quá X lần mặc định là T3 |
| Quota, rate limit | `glitch_ai.guard.ratelimit` (một số chỗ fail open khi Redis chết) | Hiện trạng thái quota. Fail open được ghi lại trong runbook |
| Điều khiển khẩn cấp | env, phải khởi động lại | Cờ runtime `ai.<svc>.<feature>.enabled`, service đọc lại mỗi ≤10 giây, mặc định an toàn khi không đọc được. "Dừng khẩn cấp" theo service, task hoặc community là T2 khẩn cấp: bật alert và tạo review |
| Lens | Route audit theo kênh, `disable_community` trong store | Bản ops: tắt theo community (T2), audit xuyên kênh, purge và backlog vector (đọc metric) |
| Interpreter | Consent, cache | Tắt theo community (T2), xem lỗi và độ trễ |
| Voice Memory | Consent, worker | Tắt theo community (T2), xem job. **Không bao giờ hiện transcript** |

---

## 12. Observability (theo Definition of Done)

- **Metric** (nhãn có giới hạn, không có id):
  - `ops_actions_total{service, action, tier, outcome}`
  - `ops_auth_logins_total{result}`, `ops_auth_stepups_total{result}`
  - `ops_sessions_active`
  - `ops_approvals_pending{domain}`
  - `ops_breakglass_active`
  - `ops_introspect_duration_seconds`, `ops_introspect_errors_total`
- **Alert** (mỗi alert có runbook, promtool test và dòng trong catalog):
  - `OpsBreakGlassActivated` (P2, báo ngay cho security);
  - `OpsDeniedSpike` (nhiều thao tác bị từ chối từ một staff, P2);
  - `OpsBulkSuspensions` (P2);
  - `OpsStaffLoginFailures` (P3);
  - `OpsApprovalExecutionStuck` (P3);
  - `OpsIntrospectionUnavailable` (P2: thao tác ghi đang fail closed);
  - `OpsEmergencyStopUsed` (P2).
- **Dashboard** "GLITCH ops": thao tác theo mức rủi ro và kết quả, phê duyệt, break-glass, đăng nhập staff.
- **Log:** không log token, mã MFA, PII hay nội dung bằng chứng. Mọi log có `request_id`.
- Kiểm bằng `tools/obs-verify.py`.

---

## 13. Các phase triển khai

Cỡ việc: S nhỏ, M vừa, L lớn. Mỗi phase là một PR, hoặc một chuỗi PR nhỏ, và có điều kiện nghiệm thu riêng.

| Phase | Nội dung | Cỡ | Nghiệm thu |
|---|---|---|---|
| **0. ADR và thiết kế** | GL-ADR-068 (Proposed → Accepted). `contracts/ops/permissions.yaml` v1. Contract `ops-auth`, `ops-approvals`, `ops-audit`. Chốt các quyết định D1–D10 | M | Owner duyệt ADR. Không còn quyết định mở nào chặn Phase 1 |
| **1. Bảo mật staff** | Migration `identity.staff_*`, `ops_sessions`, `ops_approvals`, `ops_audit`. Đăng nhập staff, TOTP và recovery code, phiên ops, token ops, issuer và khoá ký riêng, JWKS ops nội bộ, introspection, `identity-cli staff bootstrap`. **Backend phê duyệt** (cần cho gán `PLATFORM_ADMIN` và cho T3 của Phase 2). Thư viện `opsauth` (Go, Python). Gán vai trò theo luật quản trị quyền | L | Test âm theo `.claude/rules/security-auth.md` (token hết hạn, sai issuer, sai `client_id`, `token_use=access` gọi `/ops`, `alg=none`/HS256, `kid` lạ, JWKS chết thì 503). Thêm: phiên đã thu hồi; thiếu MFA; step-up quá hạn; tự gán quyền; tự duyệt; gán quyền không có người duyệt. `security-reviewer` review. Integration không skip |
| **2. Sửa danh tính operator của Payment và Commerce** | Payment: `/ops/v1/refunds/{id}/retry\|manual-settle`, `/ops/v1/intents/{id}/refunds`, dead letter; operator lấy từ token; bảng `payment.ops_audit`. Commerce: `/ops/v1/gift-sends/{id}/refund` (cùng lỗ hổng ở `flares.go`), `commerce.ops_audit`. Route `/internal` của operator trả `410 use_ops_api`. **`tools/ops-cli`**: công cụ dev đi qua luồng đăng nhập staff thật (không tự cấp token), để runbook làm được khi chưa có UI | M | Gửi `operator_id` trong body bị bỏ qua hoặc từ chối. Thiếu token ops thì 401; thiếu quyền thì 403; manual-settle không có phê duyệt thì 403 `approval_required`. Test âm đầy đủ |
| **3. Thực thi trạng thái tài khoản** | Use case đình chỉ, mở lại, vô hiệu trong Identity: một transaction gồm đổi trạng thái, thu hồi mọi refresh family, audit và outbox `identity.user.status_changed`. Realtime ngắt socket của user. Resolver của các service nhận event để xoá cache (TTL ≤60 giây làm lưới an toàn). Kiểm từng service Go và Python có từ chối user không `ACTIVE` | M | Sau khi đình chỉ: đăng nhập và refresh trả 401 ngay; WebSocket đóng trong ≤5 giây; mọi service từ chối trong ≤60 giây (có test integration). Mở lại tài khoản không khôi phục phiên cũ |
| **4. Khung `apps/ops` và `libs/ts/ui`** | Tách thư viện UI (một commit không đổi giao diện web). `apps/ops` (Nx project, `ops.localhost:3002`), đăng nhập staff, **WebAuthn**, layout, dải môi trường, command palette, mẫu Index và Detail, ActionDialog, StepUp, Staff & Access (đọc và gán vai trò), Audit (phần Identity), Overview tối thiểu | L | `web:*` và `ops:lint\|typecheck\|test-unit\|build` pass. Kiểm axe. Đăng nhập staff hoạt động end-to-end có MFA. Không token nào xuất hiện trong JS trình duyệt (kiểm bằng test) |
| **5. UI phê duyệt và break-glass** | `breakglass_grants` (backend phê duyệt đã có từ Phase 1), hộp "Cần duyệt", banner và đồng hồ break-glass, reconciler cho bước báo EXECUTED, alert | M | Không tự duyệt được. Phê duyệt không dùng được cho action, target hay tham số khác. Phê duyệt hết hạn hoặc đã dùng thì bị từ chối. Break-glass hết giờ tự đóng. Mỗi lần đọc trong break-glass có dòng audit |
| **6. Users, Communities, T&S, Inbox** | `/ops/v1` của Identity, Community và Messaging. Snapshot bằng chứng báo cáo (migration mới, bỏ cascade làm mất bằng chứng). Hàng đợi báo cáo có bảo vệ người duyệt. Inbox gom việc | L | Luồng E2E: báo cáo → T&S xem bằng chứng → gỡ tin → đình chỉ → audit ở cả 3 service. Bằng chứng vẫn còn sau khi tin bị xoá |
| **7. Billing, Payments, Commerce** | UI cho Phase 2. Subscription override. Ví, quà, đối soát | M | Hoàn tiền và manual settle chạy qua phê duyệt. Không có số tiền nào đổi mà thiếu audit |
| **8. AI Control Center** | 8a: profile, usage và budget chỉ đọc; tắt Lens, Interpreter, Voice Memory theo community. 8b: sổ cái usage, ghi đè ngân sách, cờ khẩn cấp runtime. 8c: chính sách model có phê duyệt | L | Dừng khẩn cấp có hiệu lực trong ≤10 giây, không cần khởi động lại, kèm alert và review. Luật model local cho dữ liệu riêng tư không tắt được từ UI (có test) |
| **9. Live & Media, Discovery & Content, Configuration, System Health, Support** | Các route `/ops/v1` còn lại. Cờ runtime theo service. Health qua allowlist PromQL. Case (owner theo D7) | L | Health hiện "không rõ" khi Prometheus chết. Sửa cấu hình T3 cần phê duyệt và có diff |
| **10. Tìm kiếm audit tập trung và hardening** | Event `audit.ops.*` vào kho chỉ đọc. Pen test nội bộ, review cuối của `security-reviewer`, audit WCAG | M | Tìm được một hành động xuyên service theo `correlation_id` |

**Kiểm tra cho mọi phase:**
- chạy target `nx run` nhỏ nhất cho từng project bị đụng;
- integration bằng testcontainers, đọc kỹ dòng SKIP;
- promtool test cho alert mới;
- cập nhật `current-repository-map.md` và `architecture-drift.md`;
- báo rõ phần nào chưa kiểm.

---

## 14. Kịch bản lỗi

| Tình huống | Hành vi mong đợi |
|---|---|
| Identity chết | Không đăng nhập được. BFF không kiểm được phiên nên từ chối mọi request. Service từ chối thao tác ghi (`503 authority_unavailable`). Alert `OpsIntrospectionUnavailable` |
| Một service miền chết | Chỉ panel hoặc trang của miền đó báo lỗi kèm nút thử lại. Inbox hiện nguồn nào thiếu |
| Phê duyệt xong nhưng thực thi lỗi | Phê duyệt vẫn là APPROVED tới khi hết hạn. Thực thi lại an toàn nhờ idempotency key. Phê duyệt chỉ dùng được một lần |
| Bấm đúp hoặc mạng gửi lại | `Idempotency-Key` trả cùng kết quả, không có dòng audit thứ hai |
| Staff bị bớt quyền giữa chừng | BFF chặn ngay. Thao tác ghi bị chặn trong ≤10 giây. Thao tác đọc hết hiệu lực trong ≤5 phút |
| Ghi audit lỗi | Thay đổi rollback và trả 500. Không có thay đổi nào mà thiếu audit |
| Prometheus hoặc Alertmanager chết | Health hiện "không rõ" (xám), không bao giờ xanh |
| Staff mất thiết bị MFA | Dùng recovery code. Nếu hết code, `PLATFORM_ADMIN` khác reset MFA (T3, có duyệt) và mọi phiên bị thu hồi |
| Tài khoản staff bị chiếm | Thu hồi mọi phiên và đình chỉ staff. Dùng Audit Explorer lọc theo actor. Alert `OpsDeniedSpike` hoặc break-glass có thể đã kêu trước đó |
| Ops BFF bị chiếm | Token sống 5 phút. Service vẫn tự kiểm quyền và introspect. T3 cần người thứ hai qua WebAuthn, nên kẻ chiếm BFF không tự hoàn tất được |
| Lệch giờ | Token có leeway ≤30 giây. Phê duyệt và break-glass tính giờ theo Identity |
| Báo cáo trỏ tới tin đã xoá | Snapshot bằng chứng vẫn còn (Phase 6) |

---

## 15. Ngoài phạm vi

- Quản trị Terraform, AWS, Kubernetes, cơ sở dữ liệu; xem hoặc sửa secret; shell; SQL tuỳ ý; log thô (Loki) và Grafana đầy đủ.
- Mạo danh người dùng và "xem như người dùng".
- Thiết kế lại các tính năng lõi đã xong. Mọi thay đổi chỉ thêm route `/ops/v1` và use case mới.
- Tạo tài nguyên AWS trả phí khi chưa có phê duyệt riêng.

---

## 16. Quyết định chờ owner

| # | Câu hỏi | Khuyến nghị |
|---|---|---|
| D1 | Danh tính staff: realm trong Identity hay user pool Cognito | **Đã chốt 2026-12-10: realm trong Identity** (§1.2) |
| D2 | `apps/ops` chạy ở đâu khi lên môi trường thật | Sau VPN hoặc allowlist IP, domain riêng |
| D3 | Có báo cho người dùng sau khi dùng break-glass không | Có, sau 30 ngày, trừ khi đang có giữ dữ liệu vì pháp lý |
| D4 | Ngưỡng biến thao tác hàng loạt và số tiền thành T3 | Hàng loạt từ 25 đối tượng, hoàn tiền mọi mức (MVP) |
| D5 | Ai được hiện PII, và hiện trong bao lâu | Chỉ SUPPORT và TRUST_SAFETY, từng trường một, 60 giây |
| D6 | Có liên kết tài khoản staff với tài khoản người dùng không | Có (tuỳ chọn), để chặn thao tác lên chính mình |
| D7 | Ai giữ dữ liệu case và SLA của Support | Một service `support` mới (cần ADR riêng) ở Phase 9. Trước đó Inbox chỉ gom việc |
| D8 | Cờ runtime nằm ở đâu | Mỗi service tự giữ (`<svc>.runtime_flags`), không có kho cờ trung tâm |
| D9 | Giữ snapshot bằng chứng báo cáo bao lâu | 180 ngày sau khi đóng báo cáo |
| D10 | Thời gian rảnh và thời hạn tối đa của phiên ops; cửa sổ step-up | 30 phút, 10 giờ, 5 phút |

---

## 17. Nguồn tham khảo

- Shopify Polaris: [Index table](https://polaris-react.shopify.com/components/tables/index-table), [Resource index pattern](https://shopify.dev/docs/api/app-home/patterns/templates/resource-index)
- IBM Carbon: [Data table usage](https://carbondesignsystem.com/components/data-table/usage/), [Filtering pattern](https://carbondesignsystem.com/patterns/filtering)
- GitHub Primer: [Confirmation dialog guidelines](https://primer.style/product/components/confirmation-dialog/guidelines), [Delete pattern](https://primer.style/product/scenario-patterns/delete)
- Stripe: [Workbench](https://docs.stripe.com/workbench/overview), [Dashboard search](https://docs.stripe.com/dashboard/search)
- Okta: [System Log filters and search](https://help.okta.com/en-us/Content/Topics/Reports/syslog-filters.htm)
- Twitch: [Introducing Mod View](https://blog.twitch.tv/en/2020/03/31/introducing-mod-view)
- Bảo vệ người duyệt: [ROOST Coop review console](https://roostorg.github.io/coop/1.0/user/review-console.html), [Moderation API wellness](https://docs.moderationapi.com/review/wellness), [Reddit modqueue study](https://arxiv.org/html/2509.07314v2)
- Teleport: [Access Requests](https://goteleport.com/docs/identity-governance/access-requests/)
- LaunchDarkly: [Kill switch flags](https://launchdarkly.com/docs/home/flags/killswitch), [Flag approvals](https://launchdarkly.com/blog/launched-flag-approvals/)
- Microsoft 365: [Service health](https://learn.microsoft.com/en-us/microsoft-365/enterprise/view-service-health)
- Che PII: [Squiz DXP PII in logs](https://docs.squiz.net/squiz-dxp/latest/monitoring/logs/using/pii.html), [tray.ai log masking](https://tray.ai/documentation/releases/features/log-masking), [Lookout temporary de-anonymize](https://doc.lookout.com/en/security-service-edge/secure-cloud-access-casb-solution/configuring-tenants-for-user-access-and-privacy/configuring-pii-anonymization-in-management-console/temporarily-de-anonymizing-pii/temporarily-de-anonymize-pii)
- Command palette: [Superhuman](https://blog.superhuman.com/how-to-build-a-remarkable-command-palette/), [Mobbin glossary](https://mobbin.com/glossary/command-palette)
- Case management: [Datadog Case Management](https://datadoghq.com/blog/track-issues-datadog-case-management), [ServiceNow case management](https://www.servicenow.com/docs/r/zurich/customer-service-management/configure-csm-case-management.html)
- Hỗ trợ khách hàng và mạo danh: [Retool, What makes a great admin portal](https://retool.com/blog/what-makes-a-great-admin-portal), [WorkOS, Support impersonation](https://workos.com/blog/support-impersonation-delegated-sessions), [Ory, Identity-level impersonation](https://www.ory.com/blog/identity-level-impersonation)
