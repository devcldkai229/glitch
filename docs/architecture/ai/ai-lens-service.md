# AI-9 · Lens & Connected Knowledge: kế hoạch triển khai Phase A → D

> **Status:** PLAN đã duyệt (Q1–Q8 chốt 2026-12-07) · ADR [GL-ADR-066](../architecture-decisions.md) **Accepted** (2026-12-07)
> **Thiết kế gốc:** [GLITCH_AI-09_Lens_Connected_Knowledge_Master_Design.md](GLITCH_AI-09_Lens_Connected_Knowledge_Master_Design.md) (target design, PROPOSED).
> **Quyết định của owner (2026-12-07):** làm Phase A → D. Lens chỉ chạy trên một channel khi **người dùng đã cho phép đọc** và **đã kết nối GitHub cho đúng channel đó**. Không có chế độ "đọc toàn community" và không tự kết nối.
> Chưa viết code. Mọi mục dưới đây cần owner duyệt, nhất là §7 (các câu hỏi cần chốt).

---

## 1. Audit repository (Phase A, phần đã làm)

| Yêu cầu của thiết kế | Thực tế trong repo | Trạng thái | Dùng lại hay thay đổi | Cần ADR |
|---|---|---|---|---|
| Owner của file upload, quarantine | Messaging: `messaging.uploaded_assets` có `scan_state` (PENDING/CLEAN/QUARANTINED/FAILED) và `message_attachments`. Scanner là **stub**: chỉ sniff MIME theo allowlist, không có antivirus. Bucket S3 thật (GL-ADR-035/S3 aws) | PARTIAL | Lens chỉ đọc asset `CLEAN`, qua route internal mới của Messaging (presigned GET ngắn hạn). Lens không đọc bucket trực tiếp | Không (route internal) |
| Kiểm quyền channel | Community gRPC: `ReadableChannels`, `Check`, `ai_enabled` theo community và opt-out theo channel; quyền `MANAGE_CHANNELS`, `ATTACH_FILES`, `READ_HISTORY` | IMPLEMENTED | Dùng y nguyên; không có quyền mới nào trong V1 (§3.1) | Không |
| Search là ranh giới retrieval duy nhất (R1) | Search (AI-2): index ES theo channel/seq, `/internal/v1/retrieve`, ACL theo `ReadableChannels`, kNN và BM25 | IMPLEMENTED cho tin nhắn | Search thêm **nguồn thứ hai**: chunk của artifact Lens, gắn `channel_id`. Lens không tự dựng vector store | **Có**: Search nhận loại tài liệu mới |
| Provider router | `glitch_ai.providers`: chat, embedding, speech; Meta trước, Ollama sau (GL-ADR-063). `ChatMessage.content` chỉ là text, **chưa có input ảnh** | PARTIAL | OCR bằng thư viện cục bộ (§4.2), không cần model vision. Phần giải thích ảnh bằng vision LLM để P2 | Không |
| Guard trích dẫn, ngân sách | `glitch_ai.guard.citations` (lọc ref lạ, cả khi stream), `guard.budget` | IMPLEMENTED | Dùng lại cho Quick Ask | Không |
| Lưu credential OAuth bên ngoài | Chưa có. Identity giữ khoá ký ngoài repo (`AUTH_SIGNING_KEY_FILE`); Google OAuth dùng code và PKCE, không lưu token | PLANNED | Làm theo mẫu đó: khoá GitHub App nằm ngoài repo; **không lưu** token người dùng (§3.3) | **Có** |
| Outbox, job, lease, SSE | Mẫu Python đã có ở qa, catchup, voice-memory: outbox, lease `SKIP LOCKED`, SSE qua BFF | IMPLEMENTED | Dùng lại nguyên mẫu | Không |
| Deployable mới | Quy tắc: một use case AI là một service Python; deployable mới phải có ADR | — | `services/lens` (api và worker). Số ADR: **GL-ADR-066** (số trống tiếp theo trong register) | **Có** |
| Port | Đã dùng: 8080–8099 (8095 là live lane, GL-ADR-041; 8099 là payos-mock); 9097 thuộc Alertmanager | — | **8100** cho API (sửa 2026-12-07: bản đầu chọn 8095, trùng live lane), metrics 9195 và 9295 | Không |

**Xung đột phát hiện khi audit (không thuộc AI-9):** Compose map dashboard Traefik ra host port `${TRAEFIK_DASHBOARD_PORT:-8088}`, trùng với qa (8088). Xem §7, câu Q7.

---

## 2. Phạm vi theo phase

| Phase | Giao gì | Không gồm |
|---|---|---|
| **A** | ADR GL-ADR-066 (Proposed), contract `contracts/lens-api.md`, `contracts/events-lens.md`, migration skeleton, cập nhật drift | Code chạy được |
| **B** | Lens OCR và parse tài liệu từ **file đã upload vào channel đã bật Lens**: ảnh (PNG/JPEG), PDF có text và PDF scan, DOCX, XLSX. Artifact có anchor (trang, ô, dòng); Search index chúng | Website, GitHub |
| **C** | Kết nối **GitHub read-only theo channel** (GitHub App) và **URL công khai** (có SSRF guard). Đồng bộ (poll và delta), xoá khi gỡ kết nối | Repo private của người không có quyền; webhook công khai ở local (§4.4) |
| **D** | **Quick Ask theo channel**: trả lời có trích dẫn từ tin nhắn (AI-2) và resource của channel (file\@commit#L, trang PDF, ô XLSX); web panel "Lens" trong channel | Deep Audit (Phase E), Voice Memory (Phase F) |

---

## 3. Quyền và đồng ý (yêu cầu của owner)

### 3.1 Bật Lens cho một channel (hai lớp đồng ý)
1. **Community:** `ai_enabled` bật và channel không opt-out AI. Đây là cờ đã có, dùng chung với AI-2/3/5.
2. **Channel:**
   - Lens **mặc định tắt** cho mọi channel.
   - Người có `MANAGE_CHANNELS` trên channel bật `lens_enabled` trong `lens.channel_settings`, qua màn hình đồng ý nói rõ: những gì sẽ được đọc (file đính kèm của channel, các resource được kết nối), ai sẽ thấy kết quả (mọi người đọc được channel), dữ liệu được giữ bao lâu, và model nào xử lý (Meta API trước, local sau).
   - Tắt `lens_enabled` thì xoá mọi artifact, chunk trong Search và binding của channel (§3.4).

### 3.2 Kết nối GitHub cho channel (chỉ khi người dùng cho phép)
- **Ai được kết nối:** người có `MANAGE_CHANNELS` trên channel **và** có quyền chia sẻ hợp lệ trên GitHub (Q1). Repo private cần `admin` hoặc `maintain`; repo public chỉ cần quyền đọc. Lens kiểm điều này bằng GitHub App user authorization (OAuth code và PKCE, giống luồng Google của Identity) ngay lúc kết nối.
- **Cài đặt:** người dùng cài GitHub App lên đúng các repo họ chọn (quyền GitHub: `Contents: read`, `Metadata: read`), rồi chọn repo, nhánh và đường dẫn (glob) để gắn vào **một** channel.
- **Đồng ý bắt buộc:** trước khi lưu binding, màn hình hiển thị: "Mọi người đọc được #channel sẽ hỏi được về nội dung của repo này (nhánh X, đường dẫn Y)." Người dùng phải tick xác nhận. Binding lưu `granted_by` và `granted_at`.
- **Repo private:** chỉ gắn vào channel private hoặc restricted (Q2), tức channel không guest-visible. Nội dung được đánh dấu `PRIVATE`, nên chỉ chạy model local, trừ khi channel bật `cloud_for_private` (Q4).
- **Một binding, một channel:** muốn dùng repo ở channel khác thì kết nối lại ở channel đó, và người kết nối phải có `MANAGE_CHANNELS` ở channel đó.

### 3.3 Credential
- **GitHub App:** private key nằm ngoài repo (`LENS_GITHUB_APP_KEY_FILE`, giống `AUTH_SIGNING_KEY_FILE`). `LENS_GITHUB_APP_ID`, `LENS_GITHUB_CLIENT_ID` và `LENS_GITHUB_CLIENT_SECRET` do owner đặt trong `.env`. Không commit gì trong số này.
- **Token:**
  - Installation token (sống 1 giờ) được tạo lại mỗi lần sync và chỉ nằm trong bộ nhớ.
  - Token user-to-server dùng **một lần** để kiểm quyền repo khi kết nối, rồi bỏ đi.
  - Không token nào được lưu DB hay ghi log.
  - Lens chỉ lưu `installation_id`, `repo_id`, `owner/name`, nhánh, glob, `granted_by` và `last_synced_commit`.

### 3.4 Thu hồi (critical)
| Sự kiện | Kết quả, trong 5 phút |
|---|---|
| Gỡ binding, tắt `lens_enabled`, community tắt AI | Ngừng phục vụ ngay (kiểm lúc truy vấn). Worker xoá artifact và chunk, phát sự kiện `lens.source.removed` cho Search |
| Gỡ GitHub App, repo bị xoá hoặc người kết nối mất quyền repo | Lần sync tiếp theo nhận 404 hoặc 401 từ GitHub: binding chuyển `REVOKED`, rồi xoá như dòng trên |
| File đính kèm bị xoá, tin nhắn bị xoá hoặc ẩn | Artifact của file đó bị xoá, theo sự kiện `message.deleted` hoặc khi kiểm lại lúc phục vụ |
| Người hỏi mất quyền đọc channel | Search lọc theo `ReadableChannels` lúc truy vấn (như AI-2) |

---

## 4. Kiến trúc

```text
web (panel Lens trong channel, màn hình đồng ý, kết nối GitHub)
  └─ BFF /api/gw/lens, SSE /api/bff/lens-ask
       └─ services/lens (api :8100)
            ├─ control plane: channel_settings, bindings, resources, consent, OAuth GitHub
            ├─ Quick Ask: Search /internal/v1/retrieve (tin nhắn + chunk Lens của channel) → LLM → guard trích dẫn
            └─ outbox → SNS lens.artifact.ready / lens.source.removed
       lens-worker --role=parse  (không giữ khoá GitHub: tải file CLEAN, parse, OCR, tạo artifact)
       lens-worker --role=sync   (giữ khoá GitHub App: poll repo, tải blob đã đổi, URL công khai qua SSRF guard)
       lens-worker --role=outbox|janitor
Search: consumer lens.* → index glitch-lens-chunks (gắn channel_id, source, anchor); retrieve hợp nhất có ACL
Messaging: route internal mới, chỉ đọc: presigned GET cho asset CLEAN của một channel
```

- **R5 (tách lớp không tin cậy):** parse file lạ chạy ở role `parse`. Role này không có credential GitHub và chỉ đọc được bytes. Giới hạn: mỗi file ≤ 25 MB, ≤ 300 trang PDF, ≤ 100k ô XLSX; timeout cho mỗi file; zip bomb bị chặn (DOCX/XLSX giải nén tối đa 100 MB).
- **Lưu artifact:** text đã trích lưu trong Postgres `lens.artifact_chunks` (có giới hạn kích thước), **không tạo bucket S3 mới**, nên không phát sinh chi phí lưu trữ AWS mới (§6).

### 4.1 Hợp đồng artifact (R3: có phiên bản, bất biến)
- **Định danh:** `artifact_id`, `source` (`ATTACHMENT` | `GITHUB` | `URL`), `source_ref` (asset_id, hoặc `repo@commit:path`, hoặc URL đã chuẩn hoá), `content_sha256`, `parser`\@version.
- **Chunk:** mỗi chunk có `anchor`: `page`, `sheet!A1:D20`, `path#L10-L40` hoặc `heading`.
- **Bất biến:** một phiên bản đã `ACTIVE` không bao giờ bị sửa. Commit mới tạo phiên bản mới, và phiên bản cũ thành `SUPERSEDED`. Trích dẫn vì vậy luôn trỏ tới đúng commit hoặc phiên bản.

### 4.2 Parse và OCR (Phase B)
| Định dạng | Thư viện (pip, chạy trong process) | Anchor |
|---|---|---|
| PDF có text | `pypdf` | trang |
| PDF scan | `pypdfium2` render trang, rồi OCR | trang |
| Ảnh PNG/JPEG | `rapidocr-onnxruntime` (model ONNX nhỏ cỡ 15 MB, chạy CPU, offline) | vùng (bbox) |
| DOCX | `python-docx` | heading, đoạn |
| XLSX | `openpyxl` (read-only, không chạy macro) | `sheet!range` |
| Code (GitHub) | text; ký hiệu hàm và class bằng regex theo ngôn ngữ (V1), tree-sitter để P2 | `path#Lx-Ly` |

Các thư viện trên là dependency Python của uv workspace. Không gọi binary tải về (Tesseract, ffmpeg), đúng quy tắc tooling local. OCR không gửi ảnh lên cloud.

### 4.3 GitHub sync (Phase C)
- **Poll mỗi 10 phút:**
  - `GET /repos/{o}/{r}/commits/{branch}` có ETag, nên khi không đổi gì thì trả 304 và không tốn rate limit.
  - Khi có commit mới, `compare` với commit đã sync để lấy danh sách file đổi, rồi tải blob (≤ 1 MB mỗi file, chỉ file text, đúng glob).
- **Lần đầu:** lấy tree đệ quy, giới hạn 5 000 file và 50 MB mỗi binding.
- **Webhook (`push`, `installation`):** tuỳ chọn, chỉ dùng khi có URL công khai. Ở local không có, nên chạy bằng poll (§4.4).
- **Rate limit:** 5 000 request/giờ cho mỗi installation; worker có ngân sách request riêng cho mỗi binding.

### 4.4 URL công khai (Phase C)
- **Ai được thêm:** người có `MANAGE_CHANNELS`, tối đa 20 URL mỗi channel.
- **SSRF guard:**
  - chỉ `https`;
  - resolve DNS rồi chặn IP private, loopback, link-local, metadata (169.254.169.254) và IPv6 ULA;
  - kết nối tới đúng IP đã kiểm, để chống DNS rebinding;
  - tối đa 3 redirect, mỗi lần kiểm lại;
  - không gửi cookie hay header auth;
  - chỉ nhận `text/html`, `application/pdf`, `text/plain`;
  - tối đa 10 MB, timeout 15 giây;
  - tôn trọng `robots.txt`.
- **Đồng bộ:** fetch lại mỗi 24 giờ, dùng ETag hoặc Last-Modified.

### 4.5 Quick Ask (Phase D)
- **Luồng:**
  - `POST /v1/channels/{cid}/lens/ask` (SSE) chỉ chạy khi `lens_enabled` và AI của community bật.
  - Lens gọi Search retrieve, giới hạn trong channel đó, với hai nguồn: tin nhắn và chunk Lens.
  - Bằng chứng được đánh nhãn `[E1]…`, rồi LLM trả lời; `StreamingCitationFilter` bỏ các ref không có thật.
- **Không đủ bằng chứng:** Lens trả "không đủ bằng chứng" thay vì đoán.
- **Câu trả lời:** chỉ người hỏi thấy (không đăng vào channel trong V1). Có phản hồi hữu ích hay không và có lịch sử 7 ngày.
- **Ảnh trong câu hỏi:** người hỏi gửi kèm một ảnh đã upload (ví dụ ảnh lỗi). Ảnh được OCR như Phase B, và text trích ra nằm trong câu hỏi.

---

## 5. Dữ liệu (schema `lens`, migration goose)

| Bảng | Nội dung chính |
|---|---|
| `channel_settings` | `channel_id` PK, `community_id`, `lens_enabled`, `enabled_by`, `consent_version`, `version` |
| `github_installations` | `installation_id` PK, `account_login`, `created_by`, `suspended_at` |
| `bindings` | `id`, `channel_id`, `kind` (GITHUB/URL), `installation_id`, `repo_id`, `repo_full_name`, `branch`, `path_globs`, `url`, `state` (ACTIVE/SYNCING/REVOKED/ERROR), `granted_by`, `granted_at`, `last_synced_ref`, `etag`, `version` |
| `artifacts` | `id`, `channel_id`, `binding_id` hoặc `asset_id`, `source_ref`, `content_sha256`, `parser_version`, `state` (PENDING/ACTIVE/SUPERSEDED/FAILED/DELETED), `UNIQUE(channel_id, source_ref, content_sha256)` |
| `artifact_chunks` | `artifact_id`, `ordinal`, `anchor`, `text` (tối đa 4 KB mỗi chunk) |
| `jobs` | parse và sync có lease (`SKIP LOCKED`), số lần thử, lỗi đã chuẩn hoá (không chứa nội dung) |
| `asks`, `ask_feedback` | câu hỏi (băm), danh sách bằng chứng, câu trả lời; giữ 7 ngày |
| `outbox` | `lens.artifact.ready`, `lens.source.removed` |

---

## 6. Chi phí và hạ tầng (theo quy tắc công khai chi phí AWS)

| Hạng mục | Chi phí |
|---|---|
| S3 GET (Messaging presign khi Lens tải asset CLEAN) | Bucket thật ở `ap-southeast-1`. Giá tham khảo, cần đối chiếu bảng giá AWS trước khi bật: khoảng **$0.00044 cho 1 000 GET**, và data transfer ra Internet khoảng **$0.12/GB** (máy local nằm ngoài AWS; 100 GB đầu mỗi tháng miễn phí, tính chung cả tài khoản). Ví dụ 1 000 file × 2 MB = 2 GB: nằm trong phần miễn phí, nếu vượt thì chừng $0.24. Không tạo bucket mới, không lưu trữ thêm |
| GitHub App, GitHub API | Miễn phí (rate limit 5 000/giờ mỗi installation) |
| Model | Meta API theo GL-ADR-063 (key của owner), Ollama làm dự phòng. OCR chạy cục bộ, không tốn tiền |
| Postgres, Elasticsearch | Local; index `glitch-lens-chunks` tăng theo dữ liệu (giới hạn 50 MB mỗi binding) |
| LocalStack | Queue `glitch-local-lens` cho Search consume `lens.*` (owner provision, không tính tiền) |

---

## 7. Quyết định của owner (2026-12-07)

| # | Quyết định | Cách hiện thực |
|---|---|---|
| Q1 | `MANAGE_CHANNELS` bật Lens. Kết nối repo cần thêm quyền chia sẻ hợp lệ trên GitHub | Lúc kết nối, Lens kiểm bằng GitHub user authorization: repo private cần `admin` hoặc `maintain`; repo public chỉ cần quyền đọc |
| Q2 | Repo private chỉ dùng trên channel private/restricted | Channel không có trong kết quả Community `POST /internal/v1/channels/guest-visible`. Kiểm lúc kết nối và kiểm lại ở mỗi lần sync: channel thành public thì binding bị tạm dừng (`PAUSED`) |
| Q3 | Thu hồi truy cập ngay; purge dữ liệu đang phục vụ trong 5 phút | Mọi truy vấn kiểm trạng thái binding và channel. Purge job chạy mỗi phút, alert khi một purge quá 5 phút |
| Q4 | Meta API chỉ cho dữ liệu public. Dữ liệu private mặc định local-only; cloud cần cấp phép riêng | Mỗi artifact có `sensitivity` (`PUBLIC`/`PRIVATE`). Chọn profile: `lens.*` (Meta → Ollama) hoặc `lens.*.local` (chỉ Ollama). Một câu hỏi có bằng chứng private thì dùng `.local`, trừ khi channel có `cloud_for_private` (bật riêng, có đồng ý riêng) |
| Q5 | RapidOCR + ONNX Runtime | `rapidocr-onnxruntime` trong uv workspace |
| Q6 | Local poll 10 phút; production có webhook và reconciliation | Poll luôn chạy (reconciliation). Webhook `POST /v1/github/webhook` (kiểm HMAC) chỉ bật khi có `LENS_GITHUB_WEBHOOK_SECRET` |
| Q7 | Dashboard Traefik sang host port 8079 | Xong: commit `7c1a280` trên PR #19 |
| Q8 | Ngân sách riêng cho từng workload, có hard limit | Mở rộng `glitch_ai.guard.budget` theo workload và chu kỳ. Mặc định (đổi qua env): `lens.ask` 300k token/community/tháng; `lens.ocr` 500 trang/community/ngày; `lens.parse` 200 file/community/ngày; `lens.sync` 2 000 request/installation/giờ. Vượt mức thì trả `429 budget_exceeded` hoặc hoãn job |

## 8. Kế hoạch thực hiện (sau khi duyệt)

**Trạng thái (2026-12-07):**
- A1, A2, B1: xong.
- B2: phần backend đã xong (settings và đồng ý, discovery, parse, recheck, purge, ngân sách). Màn hình đồng ý nằm ở D2.
- Còn lại: B3 → D4.

**Ghi chú triển khai:**
- `bindings` và file đính kèm dùng chung bảng `lens.sources` (kind `ATTACHMENT`/`GITHUB`/`URL`). Vì vậy `source_id` trong sự kiện và `binding_id` trong API là cùng một id.
- Purge gửi một `lens.source.removed` cho mỗi source và không gửi bản xoá cả channel với `source_id` null. Lý do: một sự kiện xoá cả channel đến muộn có thể xoá chunk mới sau khi channel bật lại.
- OCR là extra `ocr` (onnxruntime và OpenCV, khoảng 150 MB). Không cài extra này thì file scan và ảnh nhận mã `ocr_unavailable`. Owner cài bằng `uv sync --all-packages --inexact --extra ocr`.

| Bước | Việc | Kiểm chứng |
|---|---|---|
| A1 | ADR GL-ADR-066 (Proposed, chờ Accept), contract API và sự kiện, DRIFT mới | Owner duyệt ADR |
| A2 | Nhánh `feat/ai-lens` tách từ `feat/ai-qa`; dựng service (pyproject, project.json, config, metrics, health), migration `lens` | lint, typecheck, test-unit, test-integration |
| B1 | Messaging: route internal presign asset CLEAN theo channel, dùng key riêng `MESSAGING_LENS_KEY` | Go unit test có test âm (sai key, asset chưa CLEAN, sai channel) |
| B2 | Lens: channel settings và màn hình đồng ý; worker parse (PDF, ảnh, DOCX, XLSX) với giới hạn và timeout; artifact có anchor | unit test (file mẫu, zip bomb, PDF hỏng); integration (Postgres) |
| B3 | Search: consumer `lens.*`, index `glitch-lens-chunks`, retrieve hợp nhất có ACL | integration (Postgres và ES): mất quyền channel thì không thấy chunk |
| C1 | GitHub App: OAuth kiểm quyền repo, chọn repo, nhánh, glob, xác nhận đồng ý; binding | unit test: sai `state`, người dùng không có quyền repo, channel public với repo private |
| C2 | Sync: poll, ETag, compare, xoá file đã xoá, thu hồi khi 401/404 | test với GitHub API giả (fixture); không gọi GitHub thật trong test |
| C3 | URL công khai với SSRF guard | test: IP private, metadata, redirect sang IP nội bộ, DNS rebinding, quá kích thước, sai MIME |
| D1 | Quick Ask (SSE), guard trích dẫn, khi không đủ bằng chứng, phản hồi | unit và integration; golden 20 câu vi/en (theo quy tắc eval của AI-2) |
| D2 | Web: bật Lens (đồng ý), quản lý resource, kết nối GitHub, panel Ask với trích dẫn mở được file\@commit#L hoặc trang | web lint, typecheck, test-unit |
| D3 | Observability (job, rule, runbook, promtool), tooling (`services.ps1`, `dev-env-init`, CI), docs | `obs-verify` |
| D4 | `security-reviewer` review (OAuth, SSRF, thu hồi, IDOR) trước khi bàn giao, rồi mở PR | báo cáo |

**Owner phải tự làm:**
- tạo GitHub App (tôi sẽ ghi từng bước, quyền và callback URL);
- đặt các secret vào `.env` và file khoá ngoài repo;
- provision queue `glitch-local-lens`;
- kiểm E2E với một repo thật.
