# AI-5 · Catch-up & GLITCH Radio Service (`services/catchup`)

> **Status:** IMPLEMENTED (trừ GLITCH Radio) · 2026-12-07 · hợp đồng: [contracts/catchup-api.md](../../../contracts/catchup-api.md)
> - IMPLEMENTED:
>   - segment summary dùng chung (50 seq, đóng 30 ngày, mở 5 phút);
>   - digest cá nhân: xếp hạng bằng code, một lần LLM ghép, bản dự phòng tất định, dưới 15 tin thì không gọi model;
>   - mỗi lần trả đều kiểm lại ACL và bỏ nguồn đã xoá (bỏ quá 30% thì dựng lại);
>   - warmer, bản tin hằng ngày (scheduler, lease, outbox, sự kiện `catchup.digest_ready`, Notification tạo một dòng SYSTEM);
>   - API #1 (JSON và SSE), #2, #5, #6, #7;
>   - web: trang "Tóm tắt cho tôi" theo cộng đồng (SSE), kệ Home, trang bản tin hằng ngày cùng cài đặt;
>   - observability (`rules/catchup.yml`).
> - Không làm: **GLITCH Radio** (§3.4, API #3–#4), theo quyết định của owner ngày 2026-12-06.
> - PARTIAL:
>   - Messaging `range` chưa trả số reaction và vai trò tác giả, nên hai tín hiệu xếp hạng này đang bằng 0 (`pinned` đã có);
>   - chưa có ngân sách hay quota token (D-AI3 chưa quyết);
>   - warmer chỉ làm nóng các cộng đồng có người mở Catch-up trong 7 ngày qua, vì Community chưa có RPC "danh sách cộng đồng của tôi" (danh sách được ghi lại từ overview và catch-up);
>   - segment dùng chung một ngôn ngữ (`CATCHUP_SEGMENT_LANGUAGE`).
> - Thay đổi so với bản đề xuất: **port 8089** (8092 đã thuộc publishing), metrics 9189/9289. Không có route Traefik; web gọi qua BFF gateway `/api/gw/catchup` và SSE proxy `/api/bff/catchup-events`. Không dùng S3.
> **Nghiệp vụ:** bạn vắng 2 ngày, community có 400 tin mới. Mở app là thấy **"3 điều quan trọng bạn đã bỏ lỡ"** cùng tóm tắt từng channel, mỗi ý bấm vào là tới tin gốc. Bản nâng cao **GLITCH Radio** là đoạn audio khoảng 2 phút, hai "host" đọc bản tin để nghe trên đường đi.
> **Giá trị:** lý do quay lại hằng ngày. Đây là trái tim của **Community Activity Home (Option A)** và là điểm khác biệt với Discord.
> **Nền tảng:** [ai-platform-foundation.md](ai-platform-foundation.md). Đọc dữ liệu qua Messaging internal (range, read-state); **không** tự đọc ES (nếu cần thì qua `search /internal/v1/retrieve`).
> **Port:** 8092 · **Edge:** `api.localhost/catchup` · **Schema:** `catchup` · **Không cần queue mới** (pull + scheduler) · **S3:** `glitch-local-uploads/catchup/…`

---

## 1. Ý tưởng cốt lõi: **tóm tắt dùng chung, ghép riêng từng người**

Nếu tóm tắt riêng cho từng người, 1 000 người cùng vắng mặt sẽ tốn 1 000 lần tóm tắt cùng một nội dung. Thiết kế dưới đây tách làm 2 tầng:

| Tầng | Đơn vị | Dùng chung? | Cách làm |
|---|---|---|---|
| **Segment summary** | 1 channel × 1 đoạn 50 seq cố định (`segment_no = (seq − 1) / 50`) | **Có**: mọi người đọc được channel đó đều dùng chung | LLM nhỏ, chạy 1 lần cho mỗi segment đã đóng. Segment đóng thì bất biến nên cache lâu |
| **Digest cá nhân** | 1 user × 1 community × khoảng chưa đọc | Không | Xếp hạng bằng **code** (mention, announcement, reaction…), rồi 1 lần LLM ghép "3 điều quan trọng" |

```text
channel #do-an:  [seg 40: seq 2001–2050 ✓đóng] [seg 41: 2051–2100 ✓đóng] [seg 42: 2101–2117 đang mở]
user A chưa đọc từ 2030 → dùng seg 40, 41 (cache) + seg 42 (tóm tắt nóng, TTL 5 phút)
user B chưa đọc từ 2090 → dùng seg 41 (cache) + seg 42 (cache 5 phút)   → hầu như không tốn thêm token
```

Đây là chỗ thiết kế "xịn": chi phí tăng theo **lượng nội dung mới**, không tăng theo **số người đọc**.

---

## 2. Kiến trúc

```mermaid
flowchart LR
  subgraph Warm["Warmer (nền)"]
    POLL[poll last-seq<br/>community bật AI] --> SEG[Segment summarizer]
  end
  subgraph OnDemand["Theo yêu cầu"]
    API[GET /catchup SSE] --> SCOPE[Scope + unread]
    SCOPE --> SEGC[(segment_summaries)]
    SCOPE --> SEG
    SEGC --> RANK[Personal ranking - code]
    RANK --> COMP[Composer LLM]
    COMP --> VAL[Validate citations - code]
    VAL --> DG[(digests)]
  end
  subgraph Daily["Bản tin sáng"]
    CRON[Scheduler 15 phút] --> API2[build digest] --> OUT[outbox catchup.digest_ready]
    OUT --> NOTI[Notification SYSTEM + rt:user]
  end
  subgraph Radio["GLITCH Radio"]
    DG --> SCR[Script writer LLM] --> TTS[Piper TTS song song] --> FF[ffmpeg concat + loudnorm] --> S3[(S3 m4a)]
  end
  SEG --> MSG[Messaging internal range]
  SCOPE --> MSG2[Messaging read-states + last-seq]
  SCOPE --> CM[Community ReadableChannels]
```

---

## 3. Luồng chi tiết

### 3.1 Catch-up theo yêu cầu (`GET /v1/communities/{cid}/catchup`, SSE)

```mermaid
sequenceDiagram
  participant U as Client
  participant C as catchup
  participant CM as Community gRPC
  participant M as Messaging internal
  participant L as ChatModel
  U->>C: GET /catchup (SSE)
  C->>CM: ReadableChannels(user, community)
  par
    C->>M: last-seq(channels)
    C->>M: read-states(user, channels)
  end
  C->>C: unread ranges; tổng < 15 tin → trả "không có gì đáng kể" (không gọi LLM)
  C->>C: ranges_hash → digest READY trong cache? → trả luôn (sau khi recheck ACL)
  C-->>U: event scope {channels, unread_total}
  C->>C: segment cần thiết = hit cache ∪ thiếu
  loop segment thiếu (song song tối đa 4)
    C->>M: messages/range(channel, seg)
    C->>L: catchup.segment (JSON)
    C->>C: lưu segment_summaries
    C-->>U: event channel {channel_id, bullets} (tiến trình từng phần)
  end
  C->>C: xếp hạng cá nhân (code) → top 12 item
  C->>L: catchup.compose (JSON)
  C->>C: validate citations + ACL recheck + batch-get bỏ tin đã xoá
  C-->>U: event digest {highlights[3], channels[], for_you[]}
```

**Xếp hạng cá nhân (code, tất định):**

```text
score(item) = 3.0·is_announcement_channel + 2.5·mentions_me + 1.5·reply_to_me
            + 1.0·log1p(reactions) + 1.0·thread_activity + 0.8·author_is_admin
            + 0.5·pinned − 1.0·authored_by_me
```

Dữ liệu cho các tín hiệu này lấy **bằng code** khi tóm tắt segment (parse `<@uid>`, đếm reaction/thread/pin từ DTO của Messaging), rồi lưu ở `segment_summaries.meta`. Không cần LLM để biết ai được mention.

**Schema segment (`catchup.segment@v1`):**

```json
{ "items": [
    { "ref": "S1", "kind": "decision|announcement|question|event|discussion",
      "text": "Nhóm chốt deadline báo cáo vào thứ Sáu 28/11, nộp qua kênh #nop-bai.",
      "message_ids": ["…", "…"] } ],
  "quiet": false }
```

`quiet=true` khi segment chỉ toàn chào hỏi hay trò chuyện vặt. Item như vậy bị loại trước khi ghép.

**Schema digest (`catchup.compose@v1`):**

```json
{ "highlights": [ { "title": "Deadline báo cáo: thứ Sáu 28/11", "why": "Ảnh hưởng tới cả nhóm", "refs": ["S1"] } ],
  "for_you":    [ { "text": "@minh hỏi bạn về phần ERD", "refs": ["S7"] } ],
  "channels":   [ { "channel_id": "…", "bullets": [ { "text": "…", "refs": ["S3"] } ] } ] }
```

Composer **chỉ** được tham chiếu `S#` có trong input. Code ánh xạ `S#` sang `message_ids`. Ref nào lạ thì item đó bị bỏ.

### 3.2 Warmer (làm nóng segment trong nền)

```
mỗi 60s:
  channels thuộc community có settings.ai.catchup = true
  last-seq → segment nào vừa đóng (last_seq ≥ seg_end) mà chưa có summary
  → hàng đợi tóm tắt, tối đa N/phút (giới hạn theo budget của community)
```

Nhờ warmer, khi user mở app thì hầu hết segment đã có sẵn. Request theo yêu cầu thường chỉ còn **tóm tắt segment đang mở + 1 lần compose**.

### 3.3 Bản tin sáng (daily digest)

```sql
-- scheduler mỗi 15 phút: user tới giờ nhận (theo timezone của user) mà hôm nay chưa chạy
INSERT INTO catchup.daily_runs (user_id, local_date, state)
SELECT s.user_id, (now() AT TIME ZONE s.timezone)::date, 'PENDING'
  FROM catchup.user_settings s
 WHERE s.daily_enabled
   AND (now() AT TIME ZONE s.timezone)::time BETWEEN s.delivery_local_time AND s.delivery_local_time + interval '15 minutes'
   AND s.last_opened_at > now() - interval '14 days'        -- không gửi cho người đã bỏ app
ON CONFLICT (user_id, local_date) DO NOTHING
RETURNING user_id;
```

- Với mỗi user: chọn tối đa 3 community có nhiều unread quan trọng nhất, build digest (§3.1), ghi outbox `catchup.digest_ready`. Event đi SNS → queue `glitch-local-notification` (đã có) → Notification tạo SYSTEM "Bản tin sáng của bạn" và push `rt:user`.
- Nếu filter policy của queue notification do Terraform quản lý theo `event_type`, cần thêm `catchup.digest_ready` vào đó. Đây là thay đổi Terraform nên **chờ owner duyệt**.
- `daily_enabled` mặc định **false** (opt-in). Gợi ý bật lần đầu ngay trên Home.

### 3.4 GLITCH Radio

```
POST /v1/digests/{id}/radio → 202 {episode_id}   (idempotent: 1 episode / digest)
worker:
 1. catchup.radio.script (JSON): [{speaker:"A"|"B", text, refs[]}]
    ≤ 320 từ (~2 phút), mở đầu + 3 highlight + for_you + kết; chỉ dùng nội dung trong digest (không thêm dữ kiện)
 2. validate: refs ⊆ digest refs; câu nào không có ref và không phải câu dẫn chuyện → bỏ
 3. TTS từng dòng, song song (Piper vi_VN, 2 voice profile) → WAV
 4. ffmpeg: concat (khoảng nghỉ 250ms) → loudnorm −16 LUFS → AAC 64 kbps mono .m4a
 5. chapters = [{start_ms, speaker, text, message_ids}]  → bấm transcript để nhảy tới tin
 6. S3 put catchup/{user_id}/{episode_id}.m4a → state READY, expires_at = +3 ngày
GET /v1/radio/{episode_id} → {state, url(presigned 10 phút), duration_ms, chapters}
```

- **Prefetch:** chỉ tạo sẵn Radio buổi sáng cho user đã **nghe Radio trong 7 ngày qua**. Những người khác bấm "Nghe" mới tạo, để không tốn TTS vô ích.
- **Giọng:** Piper vi_VN. Amazon Polly hiện không có tiếng Việt. Nếu Piper chỉ có 1 giọng Việt đạt chất lượng thì host B dùng cùng giọng với tốc độ và cao độ khác. Phải **nghe thử và chọn khi triển khai**.
- **Chế độ tiết kiệm:** "1 host" (chỉ đọc highlight) cho gói FREE nếu D-AI3 quyết như vậy.

---

## 4. ACL, quyền riêng tư và độ tươi

| Rủi ro | Biện pháp |
|---|---|
| User mất quyền channel sau khi digest được cache | **Mỗi lần trả** (kể cả cache): `ReadableChannels` hiện tại → bỏ item thuộc channel không còn đọc được |
| Tin gốc bị xoá hoặc ẩn | Messaging `batch-get` các `message_ids` được trích → bỏ item có nguồn đã xoá. Bỏ > 30% thì tạo lại digest |
| Segment summary chứa nội dung đã bị xoá | Lúc phục vụ, kiểm `source_hash` / batch-get. `message.deleted` không xoá cache ngay (v1 không có queue) nhưng **không bao giờ được trả ra**; janitor xoá segment > 30 ngày |
| Community tắt AI | `settings.ai.catchup=false` → API trả 403 `AI_DISABLED`; janitor xoá segment và digest của community đó |
| Audio chứa nội dung cá nhân | Object S3 riêng tư, presigned 10 phút, xoá sau 3 ngày (janitor) |
| Prompt injection trong tin chat | Nội dung nằm trong `<evidence>`, model không có tool, output bị ràng buộc theo schema + refs |

---

## 5. Database (schema `catchup`)

```sql
-- migrations/00002_catchup_core.sql (goose, PROPOSED)
CREATE TABLE catchup.segment_summaries (
    channel_id      uuid NOT NULL,
    segment_no      bigint NOT NULL,
    prompt_version  text NOT NULL,
    community_id    uuid NOT NULL,
    seq_from        bigint NOT NULL,
    seq_to          bigint NOT NULL,                    -- seq cuối đã tóm tắt (segment mở: < seg_end)
    is_closed       boolean NOT NULL,
    summary         jsonb NOT NULL,                     -- {items:[{ref,kind,text,message_ids}], quiet}
    meta            jsonb NOT NULL,                     -- {mention_user_ids, reply_to_user_ids, reactions, threads, pinned, author_ids}
    source_hash     bytea NOT NULL,                     -- sha256(message ids + content_revision)
    model_id        text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,               -- đóng: +30 ngày; mở: +5 phút
    PRIMARY KEY (channel_id, segment_no, prompt_version)
);
CREATE INDEX idx_seg_expires ON catchup.segment_summaries (expires_at);   -- janitor

CREATE TABLE catchup.digests (
    id              uuid PRIMARY KEY,
    user_id         uuid NOT NULL,
    community_id    uuid NOT NULL,
    kind            text NOT NULL CHECK (kind IN ('ON_DEMAND','DAILY')),
    ranges_hash     bytea NOT NULL,                     -- hash các (channel, from, to) → cache key
    payload         jsonb NOT NULL,                     -- highlights / for_you / channels + message_ids
    state           text NOT NULL CHECK (state IN ('READY','FAILED')),
    model_id text, prompt_version text, input_tokens int, output_tokens int,
    created_at      timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,               -- +7 ngày
    CONSTRAINT uq_digest_scope UNIQUE (user_id, community_id, ranges_hash)
);
CREATE INDEX idx_digest_user_created ON catchup.digests (user_id, created_at DESC);
CREATE INDEX idx_digest_expires ON catchup.digests (expires_at);

CREATE TABLE catchup.radio_episodes (
    id            uuid PRIMARY KEY,
    digest_id     uuid NOT NULL UNIQUE REFERENCES catchup.digests (id) ON DELETE CASCADE,
    user_id       uuid NOT NULL,
    state         text NOT NULL CHECK (state IN ('PENDING','RENDERING','READY','FAILED')),
    object_key    text,
    duration_ms   integer,
    chapters      jsonb,
    voice_profile text NOT NULL,
    attempts      smallint NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL
);
CREATE INDEX idx_radio_pending ON catchup.radio_episodes (created_at) WHERE state IN ('PENDING','RENDERING');

CREATE TABLE catchup.user_settings (
    user_id              uuid PRIMARY KEY,
    daily_enabled        boolean NOT NULL DEFAULT false,
    delivery_local_time  time NOT NULL DEFAULT '07:30',
    timezone             text NOT NULL DEFAULT 'Asia/Ho_Chi_Minh',
    radio_enabled        boolean NOT NULL DEFAULT false,
    voice_profile        text NOT NULL DEFAULT 'vi_duo',
    language             text NOT NULL DEFAULT 'vi',
    last_opened_at       timestamptz,
    last_radio_at        timestamptz,
    updated_at           timestamptz NOT NULL DEFAULT now(),
    version              bigint NOT NULL DEFAULT 1
);
CREATE INDEX idx_settings_daily ON catchup.user_settings (delivery_local_time) WHERE daily_enabled;

CREATE TABLE catchup.daily_runs (
    user_id     uuid NOT NULL,
    local_date  date NOT NULL,
    state       text NOT NULL CHECK (state IN ('PENDING','DONE','SKIPPED','FAILED')),
    digest_ids  uuid[],
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, local_date)
);

CREATE TABLE catchup.digest_feedback (
    digest_id   uuid NOT NULL REFERENCES catchup.digests (id) ON DELETE CASCADE,
    user_id     uuid NOT NULL,
    rating      smallint NOT NULL CHECK (rating IN (-1, 1)),
    reason      text CHECK (reason IN ('INACCURATE','MISSED_IMPORTANT','TOO_LONG','NOT_USEFUL')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (digest_id, user_id)
);
-- + outbox_events / consumer_inbox theo chuẩn event-backbone (cho catchup.digest_ready)
```

---

## 6. API

| # | Method & path | Mục đích |
|---|---|---|
| 1 | `GET /v1/communities/{cid}/catchup` (SSE; `Accept: application/json` thì trả 1 lần) | Catch-up cho community: event `scope` → `channel` → `digest` |
| 2 | `GET /v1/me/catchup/overview` | Home: mỗi community 1 dòng ("12 tin quan trọng, 1 nhắc tới bạn"). Chỉ dùng code (unread + meta segment), **không gọi LLM** |
| 3 | `POST /v1/digests/{id}/radio` | Tạo episode (202, idempotent) |
| 4 | `GET /v1/radio/{episode_id}` | Trạng thái, URL presigned, chapters |
| 5 | `GET /v1/me/daily-digest?date=` | Bản tin sáng (nhiều community) |
| 6 | `GET` / `PUT /v1/me/catchup-settings` (+ If-Match) | Bật bản tin, giờ nhận, Radio, giọng |
| 7 | `POST /v1/digests/{id}/feedback` | 👍/👎 + lý do |
| 8 | `GET /health/live`, `/health/ready` | |

- **"Đánh dấu đã đọc hết"** sau khi xem catch-up: FE gọi Messaging `PUT /v1/channels/{cid}/read` cho các channel được bao phủ. Catch-up **không** ghi read state thay user.
- Ghi `user_settings.last_opened_at` khi gọi #1 hoặc #2, dùng cho quy tắc 14 ngày của bản tin sáng.

---

## 7. Phụ thuộc

- **Messaging internal:** `last-seq` (có sẵn), `batch-get` (có sẵn), `messages/range` (**cần thêm**), `users/{uid}/read-states` (**cần thêm**).
- **Community gRPC:** `ReadableChannels` (**cần thêm**), thông tin channel (`channel_type=ANNOUNCEMENT` để xếp hạng).
- **Notification:** tiêu thụ `catchup.digest_ready`, tạo `SYSTEM` (thêm rule vào bảng event → notification).
- **Identity:** timezone và locale mặc định khi tạo `user_settings` lần đầu.
- **Media:** Piper (binary + voice `.onnx`) và ffmpeg nằm trong image của catchup.

## 8. Hiệu năng & chi phí

| Hạng mục | Thiết kế |
|---|---|
| Segment dùng chung | Chi phí tăng theo nội dung mới, không theo số người đọc |
| Ngưỡng 15 tin | Dưới ngưỡng thì không gọi LLM |
| Warmer | Theo yêu cầu thường chỉ còn 1 segment mở + 1 lần compose |
| Model theo tầng | Segment: model nhỏ. Compose: model chính |
| SSE tiến trình | User thấy bullet theo channel trước khi có highlight |
| Radio theo hành vi | Chỉ tạo sẵn cho người thực sự nghe |
| Budget | `catchup.*` trừ quota của community (segment, vì dùng chung) và của user (compose, Radio) |

## 9. Test & DoD

- **Chia sẻ segment:** 2 user có khoảng chưa đọc chồng nhau → segment đã đóng chỉ được tóm tắt **1 lần** (kiểm bằng số lần gọi provider).
- **ACL:** user bị kick khỏi channel sau khi digest được cache → lần mở tiếp theo không còn item nào của channel đó.
- **Tin bị xoá:** tin được trích bị xoá → item bị bỏ khỏi digest khi phục vụ.
- **Ít tin:** dưới 15 tin → không có lời gọi LLM nào.
- **Citation:** mọi item trong digest có `message_ids` hợp lệ (100%, kiểm bằng code).
- **Radio:** 1 digest → đúng 1 episode khi gọi #3 nhiều lần; thời lượng 90–150s; bấm chapter nhảy đúng tin.
- **Bản tin sáng:** scheduler chạy 2 lần trong cùng cửa sổ → mỗi user chỉ có 1 `daily_runs` mỗi ngày.
- **Eval:** 20 bộ hội thoại seed có "sự kiện quan trọng" được gán nhãn → tỉ lệ highlight chứa sự kiện đó (recall), tỉ lệ highlight sai sự thật bằng 0 (kiểm thủ công + citation).
