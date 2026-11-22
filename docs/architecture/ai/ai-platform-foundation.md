# GLITCH AI — Platform foundation (shared library, model providers, guardrails)

> **Status:** ACCEPTED · 2026-11-22 (GL-ADR-029, GL-ADR-030) · phase A đang triển khai
> **Scope:** phần **dùng chung** cho 3 service AI phase đầu: [`search`](ai-search-ask-service.md) (AI-2), [`qa`](ai-qa-agent-service.md) (AI-3), [`catchup`](ai-catchup-service.md) (AI-5). Use case gốc: [ai-usecases.md](../ai-usecases.md).
> **Trạng thái code (VERIFIED `e49ac27`):** chưa có service Python, chưa có `libs/`. Đã có: gRPC `AuthzService` (Check/CheckBatch/CheckUsers/CommunityCheck) và `UsersService` (`contracts/proto`, GL-ADR-027); Messaging internal `batch-get`, `last-seq`; Redis `rt:ch:/rt:comm:/rt:user:`; queue `glitch-local-search`.
> **Owner decisions áp dụng:** mỗi use case là **một service riêng, không gộp**; provider: **Ollama trước**, sau đó AWS Bedrock và Meta Llama API.

---

## 1. Ba service riêng, một thư viện chung

```mermaid
flowchart TB
  subgraph Services["3 deployable riêng (Python, mỗi service 1 schema + 1 queue/scheduler)"]
    S["services/search :8090<br/>AI-2 Search & Ask<br/>owner: ES index + schema search"]
    Q["services/qa :8091<br/>AI-3 Q&A Agent<br/>owner: schema qa + index qa-cards"]
    C["services/catchup :8092<br/>AI-5 Catch-up & Radio<br/>owner: schema catchup + audio S3"]
  end
  L["libs/py/glitch_ai (library, KHÔNG phải service)<br/>providers · guardrails · budget · telemetry · gRPC clients"]
  S --> L
  Q --> L
  C --> L
  Q -->|gRPC/REST internal retrieve| S
  C -->|internal retrieve - tuỳ chọn| S
```

**Ranh giới (bắt buộc):**

| Service | Sở hữu | Không được |
|---|---|---|
| `search` | Index ES `glitch-messages*`, schema `search` (ledger, chunks, audit) | Ghi vào DB của service khác. Trả về bằng chứng chưa recheck ACL |
| `qa` | Schema `qa` (config, suggestion, knowledge card), index ES `glitch-qa-cards*` | Đọc trực tiếp index `glitch-messages*` (phải gọi `search` internal) |
| `catchup` | Schema `catchup` (segment summary, digest, episode), object S3 `catchup/` | Tự dựng search riêng; đọc read cursor trực tiếp từ DB Messaging |

`libs/py/glitch_ai` là **thư viện** (pyproject riêng, mỗi service cài bằng path dependency). Nó không có endpoint, không có DB và không có state. Như vậy không vi phạm nguyên tắc "không gộp service" (GL-ADR-003 chỉ cấm shared *business* module; lib này thuần infra).

---

## 2. Tech stack Python (đồng bộ với chuẩn Go hiện có)

| Hạng mục | Chọn | Lý do |
|---|---|---|
| Runtime | Python 3.12, `uv` (lock file) | Nhanh, lock tất định |
| HTTP | FastAPI + uvicorn, Pydantic v2 | Validate schema, SSE streaming, OpenAPI tự sinh |
| Postgres | `asyncpg` (SQL thuần) | Hot path async, không cần ORM |
| Migration | **goose SQL** (cùng tool với Go, GL-ADR-020) | Một chuẩn migration cho mọi service; version table `<schema>.goose_db_version` |
| Elasticsearch | `elasticsearch[async]` 8.x | GL-ADR-008 |
| AWS | `aioboto3` (SQS, S3, Bedrock) | Async; endpoint LocalStack theo env |
| gRPC | `grpcio` + stub sinh từ `contracts/proto` (thêm python plugin vào `tools/proto-gen.mjs`) | GL-ADR-027: authz là hot path |
| Redis | `redis.asyncio` | Rate limit, lock, cache |
| Telemetry | OpenTelemetry SDK + GenAI semantic conventions | NFR-19 |
| Test | pytest + testcontainers (postgres, elasticsearch) + fake provider | Không gọi model thật trong CI |

**Layout mỗi service** (hexagonal, giống Go):

```text
services/<svc>/
  pyproject.toml  uv.lock  Dockerfile  project.json(Nx)
  migrations/NNNNN_*.sql                     # goose
  src/<svc>/
    domain/                                  # entity, value object, rule — không import framework
    application/<usecase>.py                 # 1 file / use case, nhận ports qua constructor
    ports/                                   # Protocol cho repo, index, client
    adapters/inbound/http/                   # FastAPI routers
    adapters/inbound/sqs/ | scheduler/       # consumer / cron
    adapters/outbound/{postgres,es,grpc,s3}/
    config.py  main.py
  tests/{unit,integration,eval}/
```

---

## 3. Model provider interface (GL-ADR-030)

### 3.1 Ba port theo **năng lực**, không theo nhà cung cấp

```python
# libs/py/glitch_ai/providers/ports.py
class ChatModel(Protocol):
    provider: str                       # "ollama" | "bedrock" | "meta"
    model_id: str
    capabilities: ChatCapabilities      # json_schema, streaming, tool_calls, vision, max_context_tokens
    async def generate(self, req: ChatRequest) -> ChatResult: ...
    def stream(self, req: ChatRequest) -> AsyncIterator[ChatDelta]: ...

class EmbeddingModel(Protocol):
    provider: str
    model_id: str
    dimensions: int
    async def embed(self, texts: list[str], kind: Literal["query", "document"]) -> list[list[float]]: ...

class SpeechSynthesizer(Protocol):
    provider: str
    voices: list[VoiceInfo]             # id, language, gender
    async def synthesize(self, text: str, voice_id: str, *, rate: float = 1.0) -> AudioChunk: ...  # PCM/WAV + duration_ms
```

`ChatRequest`: `system`, `messages`, `response_schema?` (JSON Schema), `max_output_tokens`, `temperature`, `timeout_s`, `stop`, `metadata{task, community_id, run_id}`.
`ChatResult`: `text`, `parsed?` (đã validate theo schema), `usage{input_tokens, output_tokens}`, `finish_reason`, `latency_ms`, `provider`, `model_id`.

### 3.2 Adapter và ma trận năng lực

| Adapter | Chat | Streaming | JSON schema | Embedding | TTS | Ghi chú |
|---|---|---|---|---|---|---|
| **Ollama** (mặc định dev) | `/api/chat` | ✓ | `format: <schema>` | `/api/embed` | ✗ | Local, miễn phí. Gợi ý: chat `qwen2.5:7b-instruct` (tiếng Việt tốt), embedding `bge-m3` (đa ngôn ngữ, 1024 chiều). **Cần kiểm thử lại trên máy owner** |
| **AWS Bedrock** | Converse / ConverseStream | ✓ | qua tool-use / prompt + validate | Titan Text Embeddings V2 hoặc Cohere Embed Multilingual | ✗ | **Tốn phí.** Bị khoá bởi `AI_ALLOW_PAID_PROVIDERS=false` cho tới khi owner duyệt (GL-ADR-006). Model ID phải kiểm theo region trước khi dùng |
| **Meta Llama API** | chat completions | ✓ | prompt + validate | **✗ (không có endpoint embedding)** | ✗ | Chỉ dùng cho chat. Chọn Meta làm provider embedding thì **lỗi ngay lúc khởi động** |
| **Piper** (TTS local) | — | — | — | — | ✓ (`vi_VN`, `en_US`) | Amazon Polly hiện **không có giọng tiếng Việt**, nên Radio tiếng Việt dùng Piper |
| **Fake** | ✓ | ✓ | ✓ | ✓ | ✓ | Trả kết quả tất định, dùng cho unit/integration test và CI |

> Fact check 2026-11-22: Meta Llama API liệt kê `/chat/completions`, `/completions`, `/responses`, không có embedding; trang danh sách giọng của Amazon Polly không có vi-VN. Kiểm lại khi nâng version.

### 3.3 Định tuyến theo **task profile**, không hard-code model

```yaml
# config/ai-profiles.yaml (mỗi service mount bản của mình)
profiles:
  search.ask.answer:     { chain: [ollama:qwen2.5:7b-instruct], max_out: 600, timeout_s: 20, temperature: 0.1 }
  qa.answer:             { chain: [ollama:qwen2.5:7b-instruct], max_out: 500, timeout_s: 25, temperature: 0.1 }
  qa.classify:           { chain: [ollama:qwen2.5:3b-instruct], max_out: 60,  timeout_s: 5 }
  qa.card.extract:       { chain: [ollama:qwen2.5:7b-instruct], max_out: 700, timeout_s: 40 }
  catchup.segment:       { chain: [ollama:qwen2.5:7b-instruct], max_out: 400, timeout_s: 30 }
  catchup.compose:       { chain: [ollama:qwen2.5:7b-instruct], max_out: 700, timeout_s: 40 }
  catchup.radio.script:  { chain: [ollama:qwen2.5:7b-instruct], max_out: 900, timeout_s: 60 }
embeddings:
  messages: ollama:bge-m3          # đổi model → phải reindex sang index mới (search §3.4)
tts:
  radio:    piper                  # voices: host_a, host_b
```

- `chain` là danh sách fallback, ví dụ `[bedrock:…, ollama:…]` khi được phép dùng provider trả phí. Nếu primary bị 429, timeout hay 5xx thì circuit breaker (5 lỗi trong 30s) chuyển sang model tiếp theo.
- `ProviderRegistry.chat("qa.answer")` trả một `ChatModel` đã bọc sẵn **timeout, retry (tối đa 1 lần, chỉ khi lỗi trước token đầu), circuit breaker, budget và telemetry**. Code trong use case không bao giờ gọi SDK của provider trực tiếp.

---

## 4. Guardrails dùng chung (`glitch_ai.guard`)

Mức kiểm soát **tỉ lệ với rủi ro**: việc nhẹ và hoàn tác được thì tự làm, có undo; việc nặng mới cần người duyệt.

| Guard | Cơ chế | Áp dụng |
|---|---|---|
| **ACL 2 lớp** | (1) Lọc trước: tập channel đọc được, lấy từ Community gRPC `CheckBatch` (READ_HISTORY). (2) Lúc lấy nội dung: `CheckBatch` lại cho đúng các channel của bằng chứng, rồi Messaging `batch-get` để bỏ tombstone | Mọi service |
| **Bằng chứng là dữ liệu** | Nội dung chat đặt trong khối `<evidence id="E3" channel="…">…</evidence>`. System prompt nêu rõ nội dung trong khối là dữ liệu, không phải chỉ thị. RAG **không có tool calling**: retrieval là code tất định, nên tin nhắn độc không thể kích hoạt tool (FR-077) | Mọi service |
| **Kiểm trích dẫn bằng code** | Model chỉ được trích `[E#]` có trong input. `validate_citations()` bỏ citation lạ; câu khẳng định thiếu citation thì bị bỏ, hoặc cả câu trả lời chuyển sang abstain | search, qa, catchup |
| **Schema output** | Pydantic validate; sai thì retry 1 lần với lỗi đính kèm, vẫn sai thì fallback | qa, catchup |
| **Budget** | `BudgetGuard.reserve(community_id, task, est_tokens)` → commit theo usage thật. Dùng Subscription quota (#14–16) nếu đã có; nếu chưa, dùng bộ đếm Redis tạm `ai:budget:{community}:{yyyymm}` với trần trong config | Mọi lần gọi LLM |
| **Rate limit** | Redis token bucket theo user và community | API public |
| **Consent** | Community bật AI (`settings.ai.enabled`, FR-081/127). Thiếu cờ này thì chỉ có lexical search | search, qa, catchup |
| **PII trong log** | Không log prompt hay body thô; chỉ log hash, độ dài, id | Mọi service |

---

## 5. Telemetry & eval

- **Span cho mỗi lần gọi model:** `gen_ai.system`, `gen_ai.request.model`, `gen_ai.usage.input_tokens/output_tokens`, `glitch.task`, `glitch.community_id`, `glitch.run_id`, latency và `finish_reason`.
- **Metrics:** `ai_requests_total{task,provider,outcome}`, `ai_tokens_total`, `ai_latency_seconds`, `ai_fallback_total`, `ai_abstain_total`, `ai_citation_dropped_total`.
- **Eval offline** (`tests/eval/`, chạy theo yêu cầu, không chạy trong CI mặc định): bộ câu hỏi vàng tiếng Việt và tiếng Anh do owner seed. Đo citation validity, abstain đúng, Recall@k. Đây là gate trước khi đổi model hoặc prompt.
- **Version prompt:** mỗi prompt có `prompt_id@version`, lưu cùng mọi kết quả (digest, card, answer) để có thể truy ngược và làm cache key.

---

## 6. Phụ thuộc cần bổ sung ở service khác

| Service | Bổ sung | Dùng bởi |
|---|---|---|
| Community | gRPC `ReadableChannels(user_id, community_id) → channel_ids + policy_version` (READ_HISTORY, đã lọc archive/delete) | search, qa, catchup |
| Community | `communities.settings.ai = {enabled, indexing, qa, catchup}` + `channels` opt-out (dùng jsonb settings sẵn có), đi kèm event `community.ai_settings_changed` | cả 3 |
| Messaging | `POST /internal/v1/messages/range {channel_id, after_seq, before_seq, limit≤500}` (theo `uq_messages_channel_seq`) | catchup, qa (đọc thread) |
| Messaging | `POST /internal/v1/users/{uid}/read-states {channel_ids}` | catchup |
| Messaging | `POST /internal/v1/channels/{cid}/bot-messages {author_bot_id, body, reply_to/thread_root, client_message_id}`, gửi với `kind=BOT` | qa (chế độ trả lời công khai) |
| Messaging | Event `thread.resolved` (hoặc QA tự quản lý trạng thái resolve, xem qa §4) | qa |
| Terraform `live/local` | Thêm queue `qa` = `glitch-local-qa` vào `consumer_queues`. **Cần owner duyệt `terraform apply` trên LocalStack** | qa |
| Traefik | Route `/search`, `/qa`, `/catchup` (chain protected + strip prefix) | cả 3 |
| `tools/proto-gen.mjs` | Thêm sinh code Python (`grpc_python`, `python` plugin) | cả 3 |

---

## 7. Docker Compose (dev)

- Thêm service `ollama` (image `ollama/ollama`, volume model, tuỳ chọn GPU) vào profile `ai`. Pull model bằng `ollama pull qwen2.5:7b-instruct bge-m3`.
- Thêm `elasticsearch` 8.x single-node vào profile `ai` (security bật, mật khẩu đặt trong `.env`).
- `piper` chạy trong container của `catchup` (binary + file `.onnx` của giọng đọc), không tách service.
- `ffmpeg` cài trong image của `catchup`.

## 8. Thứ tự build

1. `libs/py/glitch_ai`: ports, adapter Ollama + Fake, registry, guard (citation, schema), telemetry, gRPC client Community và Identity.
2. `search` (AI-2), vì là nền retrieval.
3. `qa` (AI-3) và `catchup` (AI-5) có thể làm song song.
4. Adapter Bedrock và Meta, cùng Piper TTS (Radio), làm khi owner duyệt chi phí và provider.
