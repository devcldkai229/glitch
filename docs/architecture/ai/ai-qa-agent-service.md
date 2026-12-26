# AI-3 · Q&A Agent Service (`services/qa`)

> **Status:** IMPLEMENTED (phần lớn) · 2026-12-06 · hợp đồng: [contracts/qa-api.md](../../../contracts/qa-api.md)
> - IMPLEMENTED: detector, answer worker, curator, API #1–#10 cùng #3b (`qa-suggestions/mine`), tin BOT qua Messaging, sự kiện realtime `qa.suggestion`, web (thẻ gợi ý, tin trả lời của GLITCH Assistant, Cài đặt › Trợ lý hỏi đáp, kho kiến thức), observability (`rules/qa.yml`).
> - PARTIAL: Q5 công khai dùng channel hiện tại và các channel **mọi thành viên đều đọc được** (Community gRPC `MemberReadableChannels`, 2026-12-26). Detector chạy chế độ pull vì queue `glitch-local-qa` chưa được apply. Card chỉ bị đánh dấu STALE khi được dùng lại (nguồn bị xoá hoặc bị ẩn); sửa nguồn thì chưa phát hiện được. Chưa có cờ `settings.ai.qa` riêng: dùng `ai_enabled` của community và opt-out theo kênh.
> - Thay đổi so với bản đề xuất: **port 8088** (8091 đã thuộc cosmetics), metrics 9188/9288. Không có route Traefik; web gọi qua BFF gateway `/api/gw/qa`.
> **Nghiệp vụ:** "trợ giảng" cho channel hỏi đáp. Một bạn mới hỏi *"cài Docker bị lỗi port 5432 thì sửa sao?"*. Câu này đã được giải đáp vài lần trước đó, nên AI gợi ý ngay lời giải cũ kèm link tới thread gốc. Thread nào được giải quyết thì AI rút thành **Knowledge Card** để lần sau trả lời nhanh và chính xác hơn.
> **Giá trị:** giảm câu hỏi lặp lại cho admin; người hỏi có câu trả lời trong vài giây thay vì vài giờ; lịch sử hỏi đáp tự tích luỹ thành tri thức.
> **Nền tảng:** [ai-platform-foundation.md](ai-platform-foundation.md) · Retrieval qua [search](ai-search-ask-service.md) `/internal/v1/retrieve`.
> **Port:** 8088 · **Edge:** BFF gateway `/api/gw/qa` (không có route Traefik) · **Schema:** `qa` · **Index ES riêng:** `glitch-qa-cards` · **Queue:** `glitch-local-qa` (**cần duyệt Terraform apply trên LocalStack**; trước đó chạy chế độ pull, §3.1).

---

## 1. Nguyên tắc hành vi ("không giành lời con người")

| # | Nguyên tắc | Cụ thể |
|---|---|---|
| Q1 | **Channel phải opt-in** | Admin bật cho từng channel: `OFF` / `SUGGEST` / `PUBLIC_REPLY` |
| Q2 | **SUGGEST: trả lời riêng, ngay lập tức** | Chỉ người hỏi thấy thẻ "Có thể giúp bạn". Không ai khác bị làm phiền |
| Q3 | **PUBLIC_REPLY: chờ con người trước** | Đợi `public_delay_s` (mặc định 120s). Nếu đã có người trả lời trong thời gian đó thì **không đăng**, chỉ còn gợi ý riêng cho người hỏi |
| Q4 | **Chỉ trả lời khi có bằng chứng** | Có ít nhất 1 card hoặc thread đã giải quyết, và `confidence ≥ min_confidence` (mặc định 0.7). Không đủ thì im lặng, không bịa |
| Q5 | **Phạm vi bằng chứng theo người xem** | SUGGEST: mọi channel người hỏi đọc được. PUBLIC_REPLY: **chỉ** channel hiện tại và các channel mà `@everyone` xem được, để câu trả lời công khai không làm lộ nội dung channel private |
| Q6 | **Có nhãn AI, gỡ được** | Tin công khai là `kind=BOT`, gắn nhãn "AI · có thể sai". Người hỏi hoặc mod bấm "Gỡ" là xoá. 👎 vượt ngưỡng thì card bị đánh dấu cần xem lại |

---

## 2. Kiến trúc

```mermaid
flowchart LR
  EV[[SQS glitch-local-qa<br/>message.created/edited/deleted]] --> DET[Detector]
  PULL[Pull poller<br/>chế độ tạm] -.-> DET
  DET -->|questions DETECTED, due_at| PG[(pg qa)]
  PG --> ANS[Answer worker]
  ANS --> CARDS[(ES glitch-qa-cards)]
  ANS -->|/internal/v1/retrieve| SEARCH[search]
  ANS --> LLM[ChatModel]
  ANS -->|SUGGEST| RT[Redis rt:user:asker]
  ANS -->|PUBLIC_REPLY| MSG[Messaging bot-messages]
  RES[POST /resolve] --> CUR[Curator worker]
  CUR -->|thread messages| MSG2[Messaging range]
  CUR --> LLM
  CUR --> CARDS
```

Một service gồm 3 worker và 1 API, chạy chung process và có thể bật/tắt riêng bằng flag `--role=api|detector|answer|curator`.

---

## 3. Luồng chi tiết

### 3.1 Phát hiện câu hỏi (Detector)

**Nguồn event:**
- **Chuẩn:** queue `glitch-local-qa`, nhận từ SNS với filter `event_type ∈ {message.created, message.edited, message.deleted}`.
- **Tạm thời** (khi chưa có queue): poller 10s/lần. Gọi Messaging `channels/last-seq` cho các channel có cấu hình khác `OFF`, rồi `messages/range` từ `qa.channel_cursors.last_seen_seq`. Thêm vài trăm ms trễ nhưng không cần hạ tầng mới.

**Lọc rẻ trước, LLM sau:**

```
1. channel_configs.mode = OFF                        → bỏ
2. kind ≠ USER, hoặc tác giả là bot                  → bỏ
3. là reply trong thread của người khác              → bỏ (đang hội thoại)
4. điểm heuristic:
     +0.4 kết thúc bằng "?"
     +0.3 có từ hỏi: "sao", "làm sao", "thế nào", "có ai", "help", "how", "why", "lỗi", "error", "bị"
     +0.2 có code block / stack trace / ảnh lỗi (OCR, khi AI-1 có)
     −0.5 < 15 ký tự
   ≥ 0.6 → câu hỏi · < 0.3 → bỏ · ở giữa → qa.classify (model nhỏ, JSON {is_question, topic})
5. INSERT qa.questions (state=DETECTED, due_at = now() nếu SUGGEST, now()+public_delay_s nếu PUBLIC_REPLY)
   ON CONFLICT (message_id) DO NOTHING                → idempotent với event trùng
```

### 3.2 Trả lời (Answer worker)

```sql
-- claim việc đến hạn
SELECT message_id, … FROM qa.questions
 WHERE state = 'DETECTED' AND due_at <= now()
 ORDER BY due_at LIMIT 20 FOR UPDATE SKIP LOCKED;
```

```mermaid
sequenceDiagram
  participant W as Answer worker
  participant M as Messaging
  participant S as search (internal)
  participant ES as qa-cards
  participant L as ChatModel
  W->>M: batch-get(question) + thread replies (PUBLIC: đã có người trả lời?)
  alt đã có câu trả lời của người
    W->>W: state=ANSWERED_BY_HUMAN, không đăng công khai (SUGGEST riêng vẫn có thể gửi)
  end
  par
    W->>ES: hybrid search cards (community, channel scope theo Q5, status=PUBLISHED, top 3)
    W->>S: retrieve(user=asker, query, channel scope theo Q5, k=6)
  end
  W->>W: không có evidence nào → state=SKIPPED
  W->>L: qa.answer (JSON schema)
  L-->>W: {answerable, confidence, answer_md, citations[E#], card_ids}
  W->>W: validate schema + citations (code)
  alt answerable && confidence ≥ min_confidence
    W->>W: INSERT qa.suggestions
    W-->>W: SUGGEST → Redis rt:user:{asker} "qa.suggestion"
    W-->>M: PUBLIC_REPLY → bot-messages (reply vào thread của câu hỏi)
  else
    W->>W: state=SKIPPED (lưu lý do)
  end
```

**Output schema (`qa.answer@v1`):**

```json
{ "answerable": true,
  "confidence": 0.82,
  "answer_md": "Lỗi do Postgres local đã chiếm port 5432. Đổi mapping thành `5433:5432` trong compose [E2], hoặc tắt service Postgres trên máy [K1].",
  "citations": ["E2", "K1"],
  "follow_up_question": null }
```

- `E#` là evidence từ search, `K#` là knowledge card.
- `confidence` do model tự đánh giá chỉ là **một** tín hiệu. Code kết hợp thêm: điểm retrieval của evidence tốt nhất, và việc có card đã PUBLISHED hay không. Model nói 0.9 nhưng điểm retrieval thấp thì vẫn bị chặn.

### 3.3 Người hỏi phản hồi

| Hành động trên thẻ gợi ý | Kết quả |
|---|---|
| **"Đã giải quyết"** | `questions.state=RESOLVED` → kích hoạt Curator (nếu chưa có card tương tự) |
| **"Không giúp được"** | Ghi feedback; nếu channel ở `PUBLIC_REPLY` thì vẫn để người khác trả lời bình thường |
| **"Đăng lên thread"** (chỉ ở SUGGEST) | Người hỏi chủ động đưa gợi ý thành tin BOT công khai. Lúc này kiểm lại Q5 cho phạm vi công khai |
| 👎 trên tin BOT công khai | Ghi feedback. ≥ 3 👎 → card liên quan chuyển `NEEDS_REVIEW`, ẩn khỏi retrieval |

### 3.4 Curator: rút Knowledge Card

**Kích hoạt khi:**
- Người hỏi bấm "Đã giải quyết", hoặc
- Mod gọi `POST /v1/questions/{mid}/resolve {answer_message_ids}`. Câu hỏi được trả lời bởi người, không cần AI gợi ý.

**Các bước:**

```
1. Messaging: câu hỏi + thread/ngữ cảnh (range ±20 tin quanh câu hỏi, hoặc toàn bộ thread)
2. qa.card.extract (JSON schema):
   { title, question_canonical, answer_steps_md, tags[], source_message_ids[], confidence, contains_secrets:bool }
3. Validate:
   - source_message_ids ⊆ tin đã đưa vào         (code)
   - contains_secrets=true, hoặc regex bắt token/key/password → không publish, chuyển DRAFT cho mod
4. Dedup: kNN trên qa-cards, cosine ≥ 0.92 → tạo version mới cho card cũ (merge) thay vì thêm card trùng
5. confidence ≥ 0.75 → PUBLISHED (mod vẫn sửa/gỡ được); thấp hơn → DRAFT
6. Embed (question_canonical + answer) → ES glitch-qa-cards; INSERT/UPDATE qa.knowledge_cards
```

**Card bị lỗi thời:** khi có `message.edited/deleted` của tin nguồn (lookup bằng GIN trên `source_message_ids`), card chuyển `STALE` và bị loại khỏi retrieval cho tới khi được curate lại.

---

## 4. Database (schema `qa`)

```sql
-- migrations/00002_qa_core.sql (goose, PROPOSED)
CREATE TABLE qa.channel_configs (
    channel_id      uuid PRIMARY KEY,
    community_id    uuid NOT NULL,
    mode            text NOT NULL CHECK (mode IN ('OFF','SUGGEST','PUBLIC_REPLY')),
    min_confidence  numeric(3,2) NOT NULL DEFAULT 0.70,
    public_delay_s  integer NOT NULL DEFAULT 120 CHECK (public_delay_s BETWEEN 0 AND 3600),
    updated_by      uuid NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1
);
CREATE INDEX idx_qa_cfg_community ON qa.channel_configs (community_id) WHERE mode <> 'OFF';

CREATE TABLE qa.channel_cursors (           -- chỉ dùng ở chế độ pull
    channel_id     uuid PRIMARY KEY,
    last_seen_seq  bigint NOT NULL DEFAULT 0,
    updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE qa.questions (
    message_id       uuid PRIMARY KEY,
    community_id     uuid NOT NULL,
    channel_id       uuid NOT NULL,
    asker_id         uuid NOT NULL,
    detect_score     numeric(3,2) NOT NULL,
    state            text NOT NULL CHECK (state IN ('DETECTED','SUGGESTED','ANSWERED_BY_HUMAN','RESOLVED','SKIPPED','FAILED')),
    skip_reason      text,
    due_at           timestamptz NOT NULL,
    attempts         smallint NOT NULL DEFAULT 0,
    resolved_answer_ids uuid[],
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    version          bigint NOT NULL DEFAULT 1
);
CREATE INDEX idx_qa_questions_due ON qa.questions (due_at) WHERE state = 'DETECTED';               -- worker claim
CREATE INDEX idx_qa_questions_channel_created ON qa.questions (channel_id, created_at DESC, message_id);  -- admin list / stats

CREATE TABLE qa.suggestions (
    id               uuid PRIMARY KEY,
    message_id       uuid NOT NULL UNIQUE REFERENCES qa.questions (message_id),
    mode             text NOT NULL CHECK (mode IN ('SUGGEST','PUBLIC_REPLY')),
    answer_md        text NOT NULL,
    confidence       numeric(3,2) NOT NULL,
    evidence         jsonb NOT NULL,           -- [{ref, message_id, channel_id}] — chỉ id, không có nội dung
    card_ids         uuid[] NOT NULL DEFAULT '{}',
    bot_message_id   uuid,                     -- khi đã đăng công khai
    state            text NOT NULL CHECK (state IN ('DELIVERED','PROMOTED','RETRACTED')),
    provider text, model_id text, prompt_version text, input_tokens int, output_tokens int,
    created_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE qa.feedback (
    suggestion_id  uuid NOT NULL REFERENCES qa.suggestions (id) ON DELETE CASCADE,
    user_id        uuid NOT NULL,
    verdict        text NOT NULL CHECK (verdict IN ('HELPFUL','NOT_HELPFUL','WRONG')),
    created_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (suggestion_id, user_id)
);

CREATE TABLE qa.knowledge_cards (
    id                  uuid PRIMARY KEY,
    community_id        uuid NOT NULL,
    channel_id          uuid NOT NULL,          -- channel nguồn → quyết định ai được thấy card
    title               varchar(200) NOT NULL,
    question_canonical  text NOT NULL,
    answer_md           text NOT NULL,
    tags                text[] NOT NULL DEFAULT '{}',
    source_message_ids  uuid[] NOT NULL,
    status              text NOT NULL CHECK (status IN ('DRAFT','PUBLISHED','NEEDS_REVIEW','STALE','ARCHIVED')),
    confidence          numeric(3,2),
    origin              text NOT NULL CHECK (origin IN ('AI','MODERATOR')),
    revision            integer NOT NULL DEFAULT 1,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    version             bigint NOT NULL DEFAULT 1
);
CREATE INDEX idx_qa_cards_community_status ON qa.knowledge_cards (community_id, status, updated_at DESC, id);
CREATE INDEX idx_qa_cards_sources ON qa.knowledge_cards USING gin (source_message_ids);   -- invalidation
```

ES `glitch-qa-cards-v1-<model>-<dims>`: `card_id, community_id, channel_id, status, text (title + question + answer, vi_folded), embedding (int8_hnsw)`, routing `community_id`. Khi query luôn filter `status=PUBLISHED` và `channel_id ∈ phạm vi Q5`.

---

## 5. API

| # | Method & path | Quyền | Mục đích |
|---|---|---|---|
| 1 | `GET /v1/channels/{cid}/qa-config` | MANAGE_CHANNELS | Xem cấu hình |
| 2 | `PUT /v1/channels/{cid}/qa-config` `{mode, min_confidence, public_delay_s}` + If-Match | MANAGE_CHANNELS (Community gRPC `Check`) + `settings.ai.qa` của community | Bật/tắt, đổi chế độ |
| 3 | `GET /v1/messages/{mid}/qa-suggestion` | chỉ người hỏi | Lấy lại gợi ý khi reload (FE nhận realtime trước) |
| 4 | `POST /v1/suggestions/{id}/feedback` `{verdict}` | người hỏi / member channel | 👍/👎/sai |
| 5 | `POST /v1/suggestions/{id}/promote` | người hỏi | Đăng công khai (SUGGEST → bot message, kiểm lại Q5) |
| 6 | `POST /v1/suggestions/{id}/retract` | người hỏi / MANAGE_MESSAGES | Gỡ tin BOT |
| 7 | `POST /v1/questions/{mid}/resolve` `{answer_message_ids?}` | người hỏi / MANAGE_THREADS | Đánh dấu đã giải quyết → Curator |
| 8 | `GET /v1/communities/{id}/knowledge-cards?status=&q=&cursor=` | member (card lọc theo channel đọc được) | Thư viện tri thức |
| 9 | `PATCH /v1/knowledge-cards/{id}` + If-Match | MANAGE_MESSAGES | Sửa, publish, archive |
| 10 | `GET /v1/communities/{id}/qa-stats?from=&to=` | MANAGE_COMMUNITY | Số câu hỏi, tỉ lệ được AI giải quyết, 👍/👎, số card |

**Realtime:** `rt:user:{asker}` → `{op:"ev", type:"qa.suggestion", payload:{message_id, suggestion_id, answer_md, sources:[{message_id, channel_id}], confidence}}`.

---

## 6. Phụ thuộc

- **search:** `/internal/v1/retrieve`.
- **Messaging:**
  - Có sẵn: `batch-get`, `last-seq`.
  - Cần thêm: `messages/range`; `bot-messages` (`kind=BOT`, author là bot hệ thống `GLITCH Assistant`, client_message_id = `suggestion_id` để idempotent).
- **Community gRPC:** `Check` (quyền cấu hình), `ReadableChannels`; danh sách channel `@everyone` xem được (thêm `PublicChannels(community_id)` hoặc cờ trong `ReadableChannels`).
- **Terraform:** queue `glitch-local-qa`, chờ owner duyệt.

## 7. Test & DoD

- **Q3:** có người trả lời ở giây thứ 60 → tin BOT không được đăng (PUBLIC_REPLY).
- **Q5:** evidence nằm trong channel private → không xuất hiện trong câu trả lời công khai, nhưng vẫn dùng được trong gợi ý riêng cho người có quyền.
- **Idempotent:** `message.created` giao 3 lần → chỉ 1 question và 1 suggestion; `bot-messages` dùng `client_message_id` để không đăng 2 tin.
- **Q4:** không có evidence → không gọi LLM (tiết kiệm token), state=SKIPPED.
- **Curator:** thread chứa token hoặc mật khẩu → card ở DRAFT, không publish.
- **Eval:** 30 câu hỏi lặp lại từ seed → tỉ lệ gợi ý đúng, tỉ lệ im lặng đúng khi không có lời giải, citation validity 100%.
- **Chỉ số sản phẩm** (dashboard #10): tỉ lệ được AI giải quyết, thời gian tới câu trả lời đầu tiên, tỉ lệ 👎.
