# GLITCH — AI Use Case Register (chốt)

> **Status:** PROPOSED — owner chốt danh sách · 2026-11-22
> **Nguồn:** GL-ADR-013; GLITCH_02 §8–§11, FR-055…099, FR-108, FR-122…129; thảo luận AI 2026-11-19.
> **Trạng thái code (VERIFIED `e49ac27`):** chưa có service AI nào. `services/` chỉ có 7 service Go; chưa có `intelligence` (Python), `moderation`, `search`.
> **Tiêu chí chọn:** (1) gắn với dữ liệu và luồng GLITCH đã có, không phải tính năng AI chung chung; (2) mỗi case có cổng an toàn rõ ràng; (3) multi-agent chỉ dùng khi các vai trò cần tool, quyền hoặc khả năng kiểm chứng độc lập; (4) demo được trong phạm vi tốt nghiệp.


> **Cập nhật 2026-11-22 (owner):** làm trước **AI-2, AI-3, AI-5**, mỗi case một service riêng. Thiết kế chi tiết: [ai/ai-platform-foundation.md](ai/ai-platform-foundation.md) · [ai/ai-search-ask-service.md](ai/ai-search-ask-service.md) · [ai/ai-qa-agent-service.md](ai/ai-qa-agent-service.md) · [ai/ai-catchup-service.md](ai/ai-catchup-service.md). Mức kiểm soát theo rủi ro: việc nhẹ và hoàn tác được → AI tự làm + undo; việc nặng → người duyệt. Kiểm trích dẫn bằng code thay cho agent kiểm tra riêng.

---

## 1. Danh sách chốt: 8 use case

| # | Use case | Nguồn | Modality | Agent | Phase |
|---|---|---|---|---|---|
| AI-1 | **Safety Cascade**: kiểm duyệt text và ảnh | Docs (FR-055…068) + Vision Shield | Text, Vision, OCR | Pipeline, không phải agent | A |
| AI-2 | **Grounded Search & Ask**: search + RAG có kiểm quyền | Docs (FR-069…082) | Text, embedding | 1 agent + Verifier | A |
| AI-3 | **Q&A Agent + Knowledge Cards** | Đề xuất | Text, ảnh lỗi, voice | Retriever, Answerer, Verifier, Curator | **A** |
| AI-4 | **Community Copilot + Permission Auditor** | Đề xuất | Text, voice | Architect, Auditor (tất định) | B |
| AI-5 | **Catch-up & GLITCH Radio** | Đề xuất | Text, TTS | Scout, Writer, Fact-checker, Voice | **A** |
| AI-6 | **Safety Council**: triage case + chống raid | Docs (FR-083…089) + Raid Defense | Text, đồ thị hành vi | Sentinel, Investigator, Judge | C |
| AI-7 | **Live Co-host** | Đề xuất | STT, dịch | Transcriber, Chat Wrangler, Archivist | D |
| AI-8 | **Agent Platform**: bot cài đặt + MCP server | Đề xuất | — | Agent bên ngoài | D |

**Case nhỏ đi kèm, không tách riêng:**
- **Voice message STT** dùng chung media worker với AI-7. Transcript được index cho AI-2 và AI-3.
- **Alt-text tự sinh** nằm trong AI-1.
- **Dịch theo yêu cầu** (Việt ↔ Anh, cache theo `(message_id, content_revision, lang)`) dùng chung pipeline dịch của AI-7.

---

## 2. Đã cắt hoặc hoãn (và lý do)

| Mục | Quyết định | Lý do |
|---|---|---|
| Recommendation ML đầy đủ (FR-095…099: LightGBM, feature snapshot, model registry, canary; khoảng 16 entity Analytics) | **Hoãn** | Chưa có dữ liệu hành vi; công sức lớn nhất nhưng giá trị demo thấp nhất. Thay bằng **heuristic + embedding similarity** (FR-091…094 vẫn đạt) |
| Onboarding matchmaker bằng LLM | **Gộp** vào phần recommendation heuristic, chỉ dùng LLM rerank khi đã đo được lợi ích | Tránh gọi LLM cho từng user mới mà không có bằng chứng |
| Speech guard cắt stream tự động | **Cắt** | Rủi ro false positive khi đang live; AI-7 chỉ cảnh báo streamer |
| Tự động dịch mọi tin nhắn | **Cắt**, chỉ dịch theo yêu cầu | Chi phí tỉ lệ thuận với volume chat, giá trị thấp |
| Agent tự đăng hoặc tự thực thi không qua người duyệt | **Cấm** | FR-086/087 |
| LLM trên đường nóng khi gửi tin | **Cấm** | GLITCH_02 §8, J05 |
| Framework multi-agent nặng | **Không dùng** | Supervisor tự viết + schema JSON là đủ (§4) |

---

## 3. Chi tiết từng use case

### AI-1 · Safety Cascade (text + ảnh)

> **Trạng thái 2026-12-26:** phần text đã viết (`services/moderation`, GL-ADR-070 Proposed, [thiết kế](ai/ai-moderation-service.md)), chưa chạy cùng cả hệ thống. Khác bản dưới ở một điểm: mọi bước chạy **sau** khi tin được gửi. Phần ảnh, OCR, alt-text: PLANNED.

- **Luồng text:** rule tất định trước khi commit (keyword, link policy, rate limit: FR-055/056) → sau commit, event `message.created` → classifier → `moderation_case` → hành động theo policy (FR-058…060).
- **Luồng ảnh** (lấp gap D-M3: asset `PENDING` hiện không ai tải được):
  1. Classifier nhẹ (NSFW, máu me) chạy CPU, khoảng vài chục ms.
  2. OCR, rồi đưa phần chữ qua **cùng pipeline text** để chặn link lừa đảo, mã QR scam hay chữ cấm được đăng dưới dạng ảnh.
  3. LLM đa phương thức **chỉ** chạy khi tầng 1–2 không đủ tin cậy: ảnh chuyển khoản giả, phishing, mạo danh admin.
- **Đầu ra:** `scan_state` CLEAN/QUARANTINED, alt-text, OCR text cho Search.
- **Gate:** auto-hide chỉ khi vượt ngưỡng confidence đã được eval; ban luôn cần người duyệt; có kháng cáo (FR-064); model không ổn định thì tắt AI, rule tất định vẫn chạy (FR-066).

### AI-2 · Grounded Search & Ask

- Search lexical trước (ELK BM25), semantic sau khi có opt-in. Hybrid chỉ dùng khi eval cho thấy có lợi (FR-072).
- Ask trả câu trả lời có trích dẫn. Lọc ACL **trước** khi retrieve và **kiểm lại** lúc lấy nội dung (FR-074/075). Không có bằng chứng thì từ chối trả lời (FR-076).
- **Verifier** kiểm mọi trích dẫn có trỏ về tin nhắn thật mà user được đọc, trước khi trả kết quả.
- Đây là **nền** của AI-3 và AI-5. Index phủ cả OCR (AI-1) lẫn transcript voice.

### AI-3 · Q&A Agent + Knowledge Cards

- Bật **theo channel** (opt-in của admin). Khi có câu hỏi mới, **Retriever** tìm thread cũ đã giải quyết, **Answerer** viết câu trả lời, **Verifier** kiểm trích dẫn.
- **Chế độ 1 (mặc định):** gợi ý riêng cho người hỏi ("Có thể bạn tìm thấy câu trả lời ở đây").
- **Chế độ 2 (admin bật):** đăng `kind=BOT` vào thread, gắn nhãn AI rõ ràng (NFR-25).
- **Curator:** khi thread được đánh dấu đã giải quyết, rút ra Knowledge Card (câu hỏi, đáp án, nguồn). Card được ưu tiên khi retrieve lần sau.
- Hiểu được ảnh chụp lỗi code (qua OCR của AI-1) và câu hỏi dạng voice message.

### AI-4 · Community Copilot + Permission Auditor

- Owner mô tả bằng chữ hoặc giọng nói: "dựng server cho nhóm đồ án 5 người, có kênh nộp bài riêng cho giảng viên".
- **Architect** (LLM) sinh **kế hoạch dạng diff**: category, channel, role, override.
- **Permission Auditor** (**không phải LLM**) gọi evaluator thật `EvaluateEffective` trong `domain/role` để dựng **ma trận quyền đã kiểm chứng** (role × channel × quyền), và cảnh báo khi có rò rỉ, ví dụ Sinh viên đọc được #giảng-viên.
- Owner duyệt từng phần → hệ thống gọi Community API #25–45 trong một job có idempotency. Diff là chạy thử, chưa ghi gì cho tới khi được duyệt (cùng tinh thần FR-122).
- **Điểm nhấn:** LLM chỉ đề xuất, còn bộ máy phân quyền tất định mới chứng minh cấu trúc đó đúng.

### AI-5 · Catch-up & GLITCH Radio

- **Catch-up (text):** tóm tắt các tin chưa đọc kể từ `read_cursors.last_read_seq`, theo channel hoặc community, mỗi ý có trích dẫn. Hiển thị trên Community Activity Home.
- **GLITCH Radio (audio):** bản tin 2–3 phút mỗi sáng dạng hai host đối thoại, tạo bằng TTS.
- **Các agent:** Scout xếp hạng (mention, announcement, thread nóng) → Writer viết → **Fact-checker** bỏ mọi câu không có bằng chứng → Voice (TTS).
- **Gate:** chỉ dùng channel user có quyền đọc **tại thời điểm tạo**; nội dung cá nhân hoá, không chia sẻ; cache theo `(user, community, ngày)`; trừ quota token và số phút audio.

### AI-6 · Safety Council (triage + chống raid)

- **Triage** (theo docs, FR-083…089): tóm tắt case, gom bằng chứng, đề xuất hành động kèm citation và confidence.
- **Chống raid:**
  - **Sentinel** theo dõi các tín hiệu bất thường: tốc độ join, nội dung trùng lặp, tài khoản mới.
  - **Investigator** truy vết bằng `invite_redemptions` (link mời nào, cụm tài khoản nào) kết hợp với kết quả AI-1.
  - **Judge** đề xuất **gói lockdown**: thu hồi link, bật slowmode, tạm khoá join, xử lý theo cụm.
- Moderator duyệt bằng một thao tác; server kiểm lại quyền khi thực thi (FR-087).
- **Tool:** chỉ đọc + `propose_action`. Không có SQL, shell, network hay credential (§10 GLITCH_02).
- **Phụ thuộc:** service Moderation (R2).

### AI-7 · Live Co-host

- **Phạm vi:** kênh LIVE (OME, một người phát) và voice message. Voice room nhiều người **ngoài v1** (FR-120).
- **Transcriber:** STT dạng stream, dùng làm caption trực tiếp, đáp ứng accessibility NFR-22.
- **Translator:** dịch caption Việt ↔ Anh.
- **Chat Wrangler:** gom chat theo ngữ nghĩa thành **Question Radar**, đẩy các câu hỏi nổi bật nhất cho streamer.
- **Archivist:** sau stream, viết recap gồm chapter có timestamp, tóm tắt và câu hỏi chưa được trả lời. Recap đăng vào thread dạng `kind=BOT`.
- Media worker chạy async, tách hẳn khỏi chat. Media hay STT chết thì chat vẫn chạy (FR-116).

### AI-8 · Agent Platform (bot cài đặt + MCP)

- **Bot** là một member có role `is_managed`. Quyền của bot = scope do owner cấp **giao với** quyền của role đó.
- **MCP server của GLITCH** cung cấp các tool: đọc channel được phép, đăng tin, search có kiểm quyền, tạo đề xuất. Xác thực bằng OAuth, scope theo từng community.
- **Gate:** kill switch cho từng bot (FR-129), rate limit, audit từng tool call (FR-088), webhook có chữ ký và chống SSRF (FR-124).
- Làm **sau cùng**, khi runtime và tool contract của AI-2…AI-6 đã ổn định. MCP chỉ expose lại đúng những tool đó.

---

## 4. Nền tảng dùng chung (AI-0, làm trước mọi case)

| Thành phần | Quyết định |
|---|---|
| `services/intelligence` (Python) | Agent runtime + media workers (GL-ADR-001: tạo khi có feature test được) |
| Orchestrator | Supervisor tự viết: có trần step, token và thời gian (FR-085); agent trao đổi qua **schema JSON đã validate**, không chat tự do với nhau |
| Tool | Bọc các internal API đã có. Quyền = **người gọi ∩ scope của agent**. Không có tool SQL, shell hay network |
| Mutation | Chung một luồng: proposal → người duyệt → execute, server kiểm lại quyền |
| Budget | Dùng quota reserve/commit của Subscription (#14–16) cho token, phút audio và số ảnh |
| Ledger | Tổng quát hoá `ai_agent_runs` / `ai_agent_tool_calls`. `agent_purpose` thành enum mở: `SAFETY_TRIAGE`, `RAID_DEFENSE`, `QA`, `COPILOT`, `CATCHUP`, `LIVE_COHOST`, `EXTERNAL_BOT` |
| Media workers | STT, TTS, OCR, vision cascade. Job async qua SQS; không bao giờ nằm trên đường nóng của chat |
| Eval (release gate) | Citation validity (AI-2/3/5), Fact-checker pass rate (AI-5), tỉ lệ moderator bác đề xuất (AI-6), độ chính xác của Auditor bằng 100% (AI-4, vì là tất định), WER (AI-7), precision/recall theo ngôn ngữ (AI-1) |
| Observability | OTel trace cho mỗi run: tool call, token, latency, chi phí theo community |

---

## 5. Lộ trình

| Phase | Nội dung | Phụ thuộc |
|---|---|---|
| **A** | AI-0 (`libs/py/glitch_ai`), **AI-2** → **AI-3** + **AI-5** (owner ưu tiên 2026-11-22) | Event backbone, ELK, Ollama |
| **A2** | **AI-1** (rule + ảnh tầng 1–2) | Phase A |
| **B** | **AI-4** | Phase A |
| **C** | **AI-6** | Service Moderation (R2) |
| **D** | **AI-7**, **AI-8** | OME media, OAuth/MCP |

---

## 6. Quyết định cần owner chốt

| ID | Câu hỏi | Đề xuất |
|---|---|---|
| D-AI1 | Provider cho LLM, embedding, STT, TTS, vision | Cloud API cho LLM; STT/TTS bắt đầu bằng cloud, self-host faster-whisper chỉ khi có GPU và đã duyệt chi phí (GL-ADR-006) |
| D-AI2 | Consent (GL-ADR-P03) | AI-2/3/5 cần opt-in theo community **và** cho phép tắt theo channel (FR-081/127); AI-7 phải hiển thị cho người xem biết đang có caption/transcript |
| D-AI3 | Trần chi phí | Token, phút audio và số ảnh theo plan; FREE chỉ có AI-1 và lexical search |
| D-AI4 | ADR mới | ADR-027 Agent Runtime + tool contract; ADR-028 media pipeline; ADR-029 MCP/bot (phase D) |
