# GLITCH AI-10 — Interpreter
## Master System Design · Realtime Multilingual Speech Intelligence

| Thuộc tính | Giá trị |
|---|---|
| Document | GLITCH-AI-10-MASTER |
| Revision | 1.0 — 2026-12-03 |
| Status | PROPOSED / Architecture review required |
| Audience | Solution Architect, Media Engineer, AI/ML Engineer, Security, SRE, Product Designer |
| Related | AI-11 Voice Memory, AI-7 Live Co-host, AI-9 Lens, AI-5 Radio, AI-2 Search |
| Source of truth | Actual code, applied migrations, accepted ADRs, SDK lockfiles and contracts |

> Target design, không phải implementation đã xác minh. AI-10 định nghĩa reusable Speech Intelligence capability. AI-11 dùng chung capture/STT khi quyền, mục đích, provider và retention tương thích, nhưng sở hữu durable meeting memory riêng. Không tự tạo service hoặc chọn số ADR trước khi Claude audit repository. SLO, schema, quotas và retention dưới đây là đề xuất cần duyệt và benchmark.

## 1. Executive design & product objectives

GLITCH Interpreter xóa rào cản ngôn ngữ trong community. Một người nói tiếng Việt, một người nói tiếng Anh hoặc tiếng Nhật có thể tham gia cùng phòng voice; mỗi người chọn ngôn ngữ phụ đề riêng. V1 tập trung dịch Việt ↔ Anh với phụ đề realtime; mở rộng ngôn ngữ và giọng nói tổng hợp sau khi chất lượng được xác minh.

**North Star:** người dùng hiểu nhau trong môi trường realtime mà không cần rời GLITCH, trong khi original audio vẫn hoạt động bình thường, danh tính người nói rõ ràng và người dùng luôn biết AI đang xử lý gì.

### 1.1 Capability matrix

| Surface | Experience | Priority |
|---|---|---|
| Community voice | Original-language captions, translated captions per listener | P1 |
| DM calls | Mutual consent, captions/translation, no history by default | P2 after privacy review |
| Livestream | Streamer/co-host opt-in captions, per-language audience delivery | P1/P2 |
| Video/screen sharing | Captions from permitted mic; screen audio separately scoped | P1 |
| Voice messages | On-demand transcript and translation via authorized attachment | P1/P2 |
| Glints / uploaded videos | Batch captions and translated subtitle tracks | P2 |
| Text messages | On-demand translation, preserve original and formatting | P1/P2 |
| Speech-to-speech | Optional synthetic translated audio | P2/P3 after latency and UX tests |
| Voice Memory / Live Co-host | Reuse final STT segments under separate consent | P1/P2 |

Non-goals: silently listen to all calls, force AI on nonconsenting users, impersonate voice, clone voice without specific rights/consent, biometrically identify speakers, translate every media frame, store interpreter history by default, replace original message, treat translation as source of truth, execute spoken commands without explicit invocation. No LLM/agent in WebRTC forwarding path. Not a certified interpretation service for medical/legal/high-stakes settings.

## 2. Architecture & bounded contexts

```mermaid
flowchart LR
  U[Participant / Viewer] --> B[BFF + existing Realtime]
  B --> C[Speech session control]
  C --> A[Community + Media admission authority]
  A --> S[LiveKit SFU]
  S --> N[Normal participant media]
  S --> W[Authorized audio subscriber]
  C --> W
  W --> V[VAD + audio normalization]
  V --> T[Streaming ASR]
  T --> O[Original caption router]
  T --> M[Translation scheduler]
  M --> R[Per-language caption router]
  O --> B
  R --> B
  M --> X[Optional TTS workers]
  X --> Y[Authorized translated audio delivery]
  T --> D[AI-11 durable sink only with separate consent]
  T --> L[AI-7 Live Co-host permitted sink]
```

### 2.1 Ownership

| Component / existing owner | Responsibility | Constraint |
|---|---|---|
| Identity / Community | User identity, channel roles, effective permissions | Actor from verified Cognito access token |
| Media Control / Broadcast | Authoritative room, track, participant, admission and lifecycle | AI participant must be separately scoped, not steal human media lease |
| Speech control plane (candidate capability) | Speech session, purpose/consent grants, language subscriptions, quotas, worker allocation/fences | No domain permission bypass |
| Speech workers | Capture, resample, VAD, ASR, bounded stream state | No persistent transcript unless explicit owner sink authorized |
| Translation/TTS workers | Language-specific outputs and scheduling | No independent access to other rooms |
| Realtime | Authorized delivery and reconnect notification | Never source of truth for consent |
| AI-11 Voice Memory | Durable transcript and meeting artifacts under separate policy | No duplicate ASR by default |
| AI-2 Search | Derived searchable artifacts if explicitly permitted | Never index transient live captions by default |
| `glitch_ai` | Provider capabilities, budgets, model routing, output validation, telemetry | Shared library, no global domain DB |
| BFF | UX aggregation and proxy | No authoritative permission decisions |

Separate control plane (small durable state) and inference data plane (CPU/GPU/live network). Reuse existing media/realtime admission APIs and AI provider router. Dedicated speech worker deployables justified by realtime scheduling and model load; speech session owner may be existing appropriate context, new service requires ADR. Offline STT/translation/TTS jobs have different latency class and may scale separately. No cross-schema FK/JOIN/DB access. No direct browser model credentials.

### 2.2 Candidate ADRs

- I1: text-first cascading ASR → translation → optional TTS, not speech-to-speech black box by default, to preserve source evidence and independent evaluation.
- I2: one authorized ASR source per compatible capture scope; fan out by language, not by viewer. No use of LLM agents for frame-level processing.
- I3: explicit purpose-specific consent, transient captions default; durable transcript only through owner and separate grant.
- I4: adaptive streaming and bounded queues, voice quality takes precedence over AI features.
- I5: language groups for translation + optional audio, no per-viewer media generation; authorization independent of topic routing.

## 3. User experience & configuration

### 3.1 Voice room

Toolbar `Interpreter` → select Original captions / Translate to my language → choose target locale → see status and consent scope. If no speech session exists, trigger explicit request to room host/participants under policy, not covert capture. A room indicator shows active purposes (`Live captions`, `Translation`, `Meeting notes`) separately. Caption panel shows speaker name/avatar from authorized roster, original and translation toggle, current language, partial/final, timestamp and low confidence badge if calibrated. No fabricated confidence; UI displays `uncertain` or `not available` when applicable. Allow text size, contrast, positioning, reduced motion and screen reader settings. Keep captions away from controls and primary content; avoid obscuring share screen.

Each listener selects preferred locale, can switch mid-call, mute captions, hide original, choose local caption history only within current authorized session. Switching locale affects future segments; optionally translate a short authorized tail from transient buffer. No automatic replay from before admission. Caption card never impersonates speaker; label as AI transcription/translation.

### 3.2 Livestream

Host enables captions in Creator Studio with policy notice. Co-hosts must agree; audience not captured unless publishing authorized mic under a separate consent scope. Viewer selects language in player, captions overlay consistent with video layout, source/synthetic label. Host can provide approved glossary for names/technical terms, review captions after session only if persisted with consent. Only popular active languages are generated in realtime; lower-priority translation can be waitlisted or disabled transparently. Viewer count is not translation job count. No hidden speech collection from viewers. For HLS/LL-HLS playback, align captions to player media timeline, not current wall-clock live event; see section 6.

### 3.3 Text, voice messages, uploaded videos

On-demand translate message uses existing message authorization and revision; original remains canonical, edit/delete invalidates translation cache. Voice message STT uses authorized object reference and safety pipeline; no new public audio URL. Uploaded videos use background subtitle jobs with time anchors and revision. File length, queue and quota policy. Export WebVTT/SRT only under same ACL. Translation of attachments reuses AI-9 OCR when needed. Do not conflate live captions and media transcript retention.

### 3.4 Optional speech-to-speech (P2/P3)

Listener chooses synthetic translated voice and controls original volume independently. Use approved neutral synthetic voices per language; no mimic/clone of speaker by default. Explicitly label translated audio. Keep original selectable. Prefer local playback of authorized translated audio segments or scoped language track with recipient permission enforcement; never publish to everyone accidentally. At most one active translated audio language per listener. Multiple speakers overlap: initial design serializes translated utterances with bounded queue and speaker attribution, or selects original captions if overlap/lag too high; do not pretend zero delay. TTS is optional and not required for V1.

## 4. Consent, authorization and lifecycle

Shared contract with AI-11: purpose-specific `LIVE_CAPTION`, `LIVE_TRANSLATION`, `TRANSLATED_AUDIO`, `MEETING_MEMORY`, `LIVE_CO_HOST`; separate provider/retention scope. V1 proposes all-human-participant consent for server-captured room audio; only process authorized microphone tracks. For public broadcast, publisher/co-host consent for their streams, not viewer consent to process microphones they never publish. Personal text translation needs resource authorization and applicable processing policy, not room capture grant. Exact policy requires product/legal review.

```mermaid
stateDiagram-v2
  [*] --> REQUESTED
  REQUESTED --> AWAITING_CONSENT
  AWAITING_CONSENT --> STARTING: approved scope + capacity
  STARTING --> ACTIVE: worker admitted with fence
  STARTING --> FAILED
  ACTIVE --> PAUSED_CONSENT: roster / purpose / policy changes
  PAUSED_CONSENT --> ACTIVE: fresh grant
  ACTIVE --> DEGRADED: queue or provider problem
  DEGRADED --> ACTIVE: recovered
  DEGRADED --> PAUSED_CONSENT
  ACTIVE --> STOPPING
  DEGRADED --> STOPPING
  PAUSED_CONSENT --> STOPPING
  STOPPING --> ENDED
```

Speech session separate from LiveKit room ID; generation prevents stale room reuse. Capture grant includes speech_session_id, media_session_id, room_generation, roster_revision, capture_epoch, purpose set, source track allowlist, provider/retention policy, expiration, worker fence. Viewer delivery grant includes audience/allowed languages, join time, policy epoch; current channel/media admission checked on subscribe/reconnect and revoke. Never use language-topic membership alone as access control. Private participant identity/roster cannot leak through captions or user counts.

### 4.1 Consent enforcement

- Admission integration ensures new participant's audio cannot reach AI before policy check (track permission + worker gate; verify actual SFU capabilities). Pause all-room mode on roster change; issue new grant after approvals. If enforcement cannot be proven, block release.
- Decline/withdraw → revoke and fence, stop processing, drop stale-epoch partials/finals, revoke delivery, notify participants. Normal voice continues. In-flight provider data cannot be retroactively recalled; policy states this explicitly. No silent resumption.
- Scope escalation (captions → durable memory or new external provider) requires new consent; reuse ASR only if intersection of purposes and audience authorized. If not compatible, choose stricter scope or separate pipeline after approval; do not duplicate data automatically.
- Access checks before provider submission, before fanout, on reconnect, before durable sink. Short-lived leases with fail-closed expiry; proactively stop on revoke event. Worker must not trust client track IDs; use Media Control mapping and room generation.
- E2EE: no server-side decrypt by default. If policy permits, explicit visible AI endpoint/key grant and documented trust change; otherwise disable or use on-device model. Never turn off encryption to make feature work.

## 5. Streaming audio and STT pipeline

### 5.1 Capture & timebase

One authorized programmatic participant/worker subscribes to relevant microphone tracks; individual audio tracks preserve participant mapping. Do not ingest camera/screen video or share-audio unless explicitly scoped. Decode/resample to model specs (e.g. 16kHz or 24kHz mono PCM depending on engine). VAD per track, pre-roll/hangover, bounded jitter buffer, avoid clipping syllables and preserve original timeline. Reconnect creates new `track_epoch`; stable participant ID remains from media authority; track ID not equivalent to a real-world speaker (shared microphone). Use monotonic meeting/media timeline, source timestamps, clock sync offsets, discontinuity markers. No audio cross-room mixing unless approved. No packet/frame spans or per-frame logs.

### 5.2 ASR adapter

```python
class StreamingASR(Protocol):
    async def open_stream(self, config, scoped_grant): ...
    async def push_frame(self, frame): ...
    async def events(self): ...  # partial / final / gap / error
    async def flush(self): ...
    async def close(self): ...
```

Adapter negotiates native streaming support, supported input format, max stream length, languages/code-switch, timestamps, partial/final semantics, provider quota, data policy, billing unit and model version. True streaming ASR preferred for low-latency captions. `faster-whisper` is a batched transcription engine; windowed streaming adapter is possible but not equivalent to native stream and needs benchmark. Use it for local-first batch/notes baseline; evaluate native streaming engines for Vietnamese/English. Whisper chunk overlap requires dedup/alignment. No unsupported confidence fields. Initial VAD/tuning: 20ms frames, pre-roll 150–300ms and hangover 300–600ms as test knobs, not fixed provider promises. Endpointing balances natural sentence boundary and latency; cap utterance/window to prevent unbounded state. Maintain restricted glossary for names/technical terms; injection-resistant bounded strings, no prompt-like instructions from untrusted user text. Detect language changes conservatively; allow source-language override.

### 5.3 Shared transcript contract (identical to AI-11)

```json
{
  "schema_version": 1,
  "speech_session_id": "uuidv7",
  "segment_id": "uuidv7",
  "source_track_id": "opaque-track-id",
  "track_epoch": 3,
  "capture_epoch": 7,
  "participant_id": "opaque-participant-id",
  "start_ms": 1456000,
  "end_ms": 1468000,
  "revision": 2,
  "is_final": true,
  "language": "vi",
  "text": "Nhóm thống nhất sử dụng PostgreSQL.",
  "confidence": null,
  "model_ref": "pinned-model-version",
  "timing_quality": "estimated|aligned",
  "policy_ref": "opaque-policy-id"
}
```

Partial event replaces same segment by revision; final immutable revision, late corrections explicit; ignore stale epoch/fence and stale partial after final. Track sequence + allocated stable segment ID before inference dedup retries, not hash of text alone. Keep transient buffers per session and no cross-session reuse of content. When AI-11 authorized, final owner commit with idempotency `(speech_session_id,segment_id,revision)`; other purposes use ephemeral delivery. Record gap reason/time on failure, no transcript fabrication. Metadata events on SNS/SQS contain only authorized references; raw caption text travels through protected streaming data plane with audience ACL. Provider callbacks/signatures verified; service actor scoped to session.

## 6. Translation design & delivery

```mermaid
flowchart TD
  A[ASR segment revision] --> B[Validate grant + source language]
  B --> C[Resolve distinct active target languages]
  C --> D[Bounded per-language translation jobs]
  D --> E[Terminology and output checks]
  E --> F[Per-language caption multicast]
  E --> G[Optional final-only TTS]
  F --> H[Client reorder and revision replacement]
  G --> I[Authorized audio queue]
```

### 6.1 Translation algorithm

- Original caption path does not wait for translation. Translate stable partial only if useful and within budget; V1 default translate finalized short utterances, optionally debounced stable partials later. Cancel superseded partial translation tasks. Full sentence/context quality vs delay measured explicitly.
- Choose target locale and provider via `glitch_ai` capability registry; dedicated MT for speed, LLM structured translation for context when necessary, bounded previous 1–3 turns or token cap with same ACL. Never include all previous meeting history by default. Source equal target → original passthrough. Preserve names, code, links, numbers, negation, dates, markdown safely; do not embellish or answer questions. No tool calling during translation. Mark uncertainty rather than normalize away critical details.
- Translation job key `(speech_session_id, segment_id, source_revision, target_locale, glossary_version, model_ref, policy_epoch)`; single-flight per compatible scope. A single translation reused by authorized viewers selecting same language. Never share between rooms or incompatible ACL/retention policies. If provider fallback changes version, emit explicit new output revision and route consistently; no silent transfer of local-only content.
- Context pack includes source language, target language, glossary ID, bounded previous authorized source segments. Source and glossary are untrusted data; LLM cannot invoke tools or execute spoken instructions. Output schema single text + optional terminology flags; sanitize HTML/control characters before render. Preserve original text. Validation includes empty/malformed output, extreme length ratio, number mismatch and supported locale; flagged translations may fallback original with warning.

### 6.2 Translation envelope

```json
{
  "schema_version": 1,
  "speech_session_id": "uuidv7",
  "segment_id": "uuidv7",
  "source_revision": 2,
  "target_locale": "en-US",
  "translation_revision": 1,
  "capture_epoch": 7,
  "start_ms": 1456000,
  "end_ms": 1468000,
  "is_final": true,
  "text": "The team agreed to use PostgreSQL.",
  "model_ref": "pinned-mt-version",
  "glossary_version": 1,
  "quality_flags": [],
  "policy_ref": "opaque-policy-id"
}
```

Use monotonic per-session delivery sequence and segment revisions; client discards old generation/revision, does not display old-language event after switch. Maintain separate original and translated channels. Realtime transport options: reuse existing authorized WS delivery or LiveKit text streams only if subscription scope, routing and privacy tested. LiveKit supports transcription text streams associated with track; do not assume SDK's default broadcast semantics are suitable for private per-language groups. Captions must not leak to room participants who lack history/consent scope. Reconnect may replay authorized bounded final segments (e.g. last 30s after join) if policy permits; partials lossy. No direct SNS/SQS in latency-critical caption path; use it for durable job/metadata events.

### 6.3 Audio/video synchronization

WebRTC live caption uses session timeline, actual receive/render time measured on client; small configurable display delay only for caption readability, never stall original audio. For HLS/LL-HLS broadcast, media player can be several seconds behind publisher. Map source timestamps to presentation timestamp/media sequence via ingest pipeline; deliver captions aligned to viewer playback (e.g. WebVTT segments or timed events) with discontinuity handling, seek and late join. If current Broadcast implementation lacks timeline mapping, do not attach real-time wall-clock captions to delayed video; stage support after ADR. Co-host separate tracks rendered with speaker labels. Report skew and late drop; no assumption all viewers see same wall-clock moment.

## 7. TTS / translated speech design

V1 caption-first; TTS opt-in only after quality/latency benchmark. Final translated utterance → TTS job → timestamped synthetic audio segment → authorized playback. TTS cache ephemeral per session and language/voice/model/revision; no repeated generation per listener. Reuse output only for identical allowed voice, policy and locale. No unbounded synthesis of partial captions. Reserve budget and validate output length, language, audio codec/sample rate, loudness and clipping. Store synthetic audio as transient buffer or short-lived authorized object; no public links. AI-5 Radio and AI-11 audio briefings reuse batch TTS but different purpose/retention.

TTS playback scheduling: bounded queue (example max 5s backlog for realtime mode, tune by UX), skip/drop outdated audio with caption fallback, avoid overlaps/feedback, preserve speaker labels. Original and translated audio mix local with user-controlled ducking; original never muted without user choice. Browser autoplay restrictions require user gesture; expose muted state. Do not promise translated speech synchronous with lip motion; report expected lag and offer captions. If translated stream is published as LiveKit track, label synthetic track, restrict subscription, exclude from ASR allowlist to prevent feedback; server verifies permissions, not just frontend filter. TTS voice rights/license and commercial use must be reviewed; no impersonation or voice cloning in V1.

## 8. Scaling and capacity planning

### 8.1 Scaling units

Let R = authorized rooms, P = source tracks per room, s = mean per-track speech fraction, W = R×P×s aggregate speech-seconds/sec. With 100 rooms, 5 tracks, s=.14 → W=70. 1,000 rooms → 700. Inference capacity C measured speech-seconds/sec/worker at target latency, U headroom .7. Worker units ≥ ceil(W/(C×U)); C=5 → 20 or 200 units respectively. These are hypothetical capacity units, not GPU count. For native continuous stream model, concurrent open streams R×P, decode and bandwidth also scale with R×P; VAD only reduces work/bill when supported. Provider stream limits/rounding and billing must be measured.

Assume one live with 10,000 viewers, two authorized speakers, 12 active language groups, aggregate utterance finalization rate 0.5/s. ASR processes two source tracks; translation worst-case ~6 group jobs/s (0.5×12), not 5,000 jobs/s. If source language also among groups, original passthrough reduces work. Delivery still scales with viewers/subscriptions (network fanout), translated payload bytes, reconnect and client rendering. If TTS enabled for three groups, ~1.5 synth jobs/s under same assumptions, not 10,000. Numbers illustrative; actual language distribution, chunking and concurrency matter. Use subscription counters with TTL/reconciliation; do not create translation jobs for languages with no eligible listeners.

### 8.2 Workload isolation

| Priority class | Workload | Overload behavior |
|---|---|---|
| Realtime media | Human audio/video | Never blocked by AI; separate SFU resources |
| Speech live | ASR final, caption routing | Admission limits; prioritize finals; bounded buffer |
| Translation live | Active target groups | Cancel obsolete partials, limit languages, fallback original |
| TTS live | Synthetic audio | Drop outdated synth, fallback captions |
| Background | Meeting summaries, upload captions, Radio | Delay/retry with queue age limit |
| Creative/deep audit | GPU generation, investigation | Separate low-priority quotas |

Apply fair per-community/session/actor admission, provider quota, worker leases and backpressure. Example initial caps 10 mic tracks for opted-in meeting, 4 active target locales per room, 12 per approved broadcast, 8h/session, 2 concurrent rooms/community; configurable and explicitly displayed. Large broadcast pool separate from small voice rooms. Autoscale based on active streams, queue age, ASR lag, measured RTF, GPU VRAM, MT token throughput, 429 and TTS backlog; not CPU only. Gracefully reject new AI sessions before degradation of normal voice. No infinite queue/retries or unbounded per-user language switching.

### 8.3 Cost model

`total_cost = ASR_billable_seconds × unit_price + MT_input/output_units × price + TTS_billable_units × price + worker_runtime + storage + egress`.

Billable ASR seconds may be all connected audio track time, rounded chunks or processed speech; don't assume VAD saves provider billing. MT cost scales with distinct active languages and finalized segments. Example 120min, aggregate speech .7 = 84min processed speech, but five always-open tracks may incur 600 stream-min depending provider. Budget per session/community and day, reserve before admission and update from actual usage. Local GPU has compute/idle cost. Restrict model/provider fallback by data policy and budget. Never silently start expensive TTS or translate every language. Report cost per successful caption-minute and per translated-language-minute.

## 9. Latency & SLO budget (proposed)

Define eligible utterance: authorized, supported language, healthy input, accepted session and capacity; measure latency with failures/gaps separate. Same-region initial scenario RTT ≤80ms, packet loss ≤1%, warmed workers, ordinary short utterances. Record P50/P90/P95/P99 and completion coverage. Budget components below are illustrative per-stage targets; percentile values cannot simply be summed as guaranteed end-to-end percentile.

| Stage | Example target P95 |
|---|---:|
| Audio receive/decode + buffer | 150ms |
| Speech endpointing after last phoneme | 600ms |
| ASR final after endpointing | 700ms |
| Translation after final | 650ms |
| Delivery + client display | 200ms |
| Optional TTS first playable audio after translation | 900ms |

| End-to-end SLI | Proposed target |
|---|---|
| First partial original caption | P95 ≤ 1.5s from utterance start where native stream supports |
| Final original caption | P95 ≤ 2.5s from utterance end (matches AI-11) |
| Final translated caption | P95 ≤ 3.5s from utterance end |
| Translated audio first playback | P95 ≤ 5s from utterance end, P2 experimental |
| Caption subscription activation | P95 ≤ 2s after approved session and admitted capacity |
| Successful eligible final segment delivery | ≥99.5% initial target, define denominator and gaps |
| Normal voice QoE | benchmark enabled vs disabled; no synchronous AI dependency |

Language pair, network, sentence length, overlapping speakers, provider cold start affect results. Benchmark before committing SLA; no promise of instant simultaneous interpretation. For batch uploads report throughput and end-to-end job completion separately. For HLS measure caption-video skew (e.g. absolute skew P95 ≤ 1s as candidate) from presentation time, not same RTC latency target. Quality targets may require longer context; evaluate latency/quality Pareto tradeoff.

## 10. Data model & persistence

| Entity candidate | Purpose / key fields |
|---|---|
| speech_sessions | id, media_session_id, room_generation, purpose_set, mode, status, policy_ref, capture_epoch, roster_revision, version |
| speech_consent_grants | participant_id, session_id, purpose, scope, policy_version, approved_at/revoked_at; unique active scope |
| speech_worker_leases | session_id, worker_id, fence, expires_at, status; one valid writer per capture partition |
| speech_preferences | user_id, target_locale, caption mode, accessibility, optional voice choice; reuse Identity/preferences owner |
| speech_usage_records | session_id, provider/model class, billable units, outcome, timestamps; idempotent usage aggregation |
| speech_glossaries | authorized scope, revision, term list/ref, owner; optional reuse resource registry |
| speech_jobs | background STT/MT/TTS job, source ref, policy, version, attempt, lease/fence, output ref |
| speech_artifacts | only for explicitly persisted upload/voice message results; source revision, policy_ref, retention, result ref |

Live captions and translation output transient by default, not transcript DB. Use bounded in-memory buffers or restricted ephemeral Redis only if approved and needed; TTL example 30s caption replay, never replay pre-admission or across epochs. AI-11 owns durable final transcript, consent for memory and derived meeting records. Avoid duplicate storage for Interpreter and Voice Memory. Session control/consent durable even when caption text transient. Use PostgreSQL owner schema, forward-only goose, UUIDv7, text+CHECK, version CAS, job/outbox pattern and query-driven indexes. Candidate runnable jobs `(status,next_attempt_at)` partial, history `(media_session_id,started_at DESC)`, unique session/worker partition lease and active grant scope. Audit actual existing schema before migration. Large allowed media artifacts in private S3/LocalStack; Elasticsearch only through Search when explicit policy permits. No cross-owner DB JOIN/FK.

## 11. API and event contracts

| Operation | Proposed behavior |
|---|---|
| POST `/speech/sessions` | request purpose, room scope, source language; idempotency and capacity checks |
| POST `/speech/sessions/{id}/consent` | own grant/decline/withdraw; policy version, expected epoch |
| POST `/speech/sessions/{id}/start` / `stop` | authorized controller, CAS, idempotent, confirm worker status |
| GET `/speech/sessions/{id}` | authorized lifecycle, available languages, degraded/paused status |
| PUT `/speech/sessions/{id}/subscriptions/me` | selected target locale, original/translation/TTS, expected session generation; validate current access |
| GET `/speech/sessions/{id}/captions` | authorized stream (transport adapted to existing Realtime); no open public stream |
| POST `/speech/translate` | authorized source message/revision or explicit input, locale; bounded request |
| POST `/speech/transcription-jobs` | authorized attachment, mode, policy; async 202 |
| GET `/speech/jobs/{id}` | status and permitted output |
| DELETE `/speech/artifacts/{id}` | revoke access then async purge if persisted |

Semantic capabilities `REQUEST_INTERPRETER`, `MANAGE_INTERPRETER`, `READ_LIVE_CAPTIONS`, `USE_TRANSLATED_AUDIO`; audit existing permission enum and role ownership before adding. No trusted client speaker_id, user_id, room mapping. Service-to-service scoped tokens and session fence. Error codes `CONSENT_REQUIRED`, `SCOPE_REVOKED`, `LANGUAGE_UNSUPPORTED`, `CAPACITY_UNAVAILABLE`, `PROVIDER_UNAVAILABLE`, `QUOTA_EXCEEDED`, `ACCESS_DENIED`, `SESSION_CONFLICT`, `PARTIAL_COVERAGE`. No provider secret leakage; retry-after for quota. Conceal resource existence as appropriate.

Metadata events: `speech.session.started.v1`, `.paused.v1`, `.ended.v1`, `speech.session.degraded.v1`, `speech.artifact.ready.v1`, `speech.artifact.revoked.v1`. Reuse repo envelope with event ID/type/schema version, aggregate ID/version, correlation/causation, trace context. Outbox/inbox, at-least-once, idempotent handlers; no raw transcript/audio in general bus. Transient caption data-plane events not durable domain events. AI-11 durable sink explicit, scoped, idempotent; AI-9/AI-2 only index approved persisted artifacts using common artifact contract and source anchors. No AI-10 retention upgrade when user merely turns on translation.

## 12. Security & privacy threat model

| Threat | Required control |
|---|---|
| Covert recording | visible participant/indicator, explicit consent and source grant before capture |
| New user heard without consent | admission-aware pause + subscription enforcement, race tests |
| Private room caption leak | recipient ACL checks, scoped subscriptions, epoch/fence, no shared public topic |
| Source spoofing | Media Control authoritative mapping, separate track identity and real speaker uncertainty |
| Prompt injection via speech/glossary | untrusted text; translation only, no tools or privileged instructions |
| E2EE bypass | no secret key extraction; authorized endpoint or disable |
| Cross-tenant batching leak | separate buffers/context, verify output routing, isolation tests |
| Cloud fallback privacy violation | policy-aware provider router, no fallback outside grant |
| Synthetic speech confusion | clear label, neutral licensed voice, no cloning, original available |
| Audio feedback loops | exclude AI output tracks, client echo tests, bounded scheduling |
| DoS via language switching | quotas/debounce, single-flight, per-language caps, priority queues |
| Sensitive content in logs | structured metadata only, no raw audio, transcripts, prompts, credentials |

No training from user content by default; evaluate external provider data retention, residency, subprocessors and licenses before production. Live captions no durable storage; volatile bounded buffers and TTL; optional memory/voice messages separate policy. Consent records retained according to approved policy. Persisted artifacts deletion revokes reads, cancels pending jobs and purges controlled caches, indexes, exports and storage; document backups and provider limits. No promise to recall captions already displayed or exported. Privacy policy, consent and jurisdiction requirements need owner/legal review.

## 13. Failure modes, observability and incident response

| Failure | System behavior |
|---|---|
| ASR timeout/disconnect | reconnect within budget, mark gap, original voice unaffected |
| MT failure | continue original caption, show translation unavailable, bounded retry |
| TTS backlog | drop stale playback, fallback captions, original unaffected |
| Worker crash | new fenced lease, re-admit, report missing interval; no fabricated replay |
| Consent authority unavailable | pause/stop capture by grant policy; fail closed |
| Out-of-order revisions | client ignores stale partials/epochs, final revisions explicit |
| Provider rate limit | enforce backoff/quota, policy-compatible fallback only |
| Viewer fanout saturation | preserve final captions, shed partials, coalesce updates, disconnect slow client safely |
| HLS timeline discontinuity | re-anchor captions or temporarily hide and indicate sync unavailable |
| AI-11 sink unavailable | bounded authorized retry or coverage gap; no implicit transcript retention for AI-10 |

Metrics candidates: `speech_active_sessions`, `speech_active_tracks`, `speech_billable_audio_seconds_total`, `speech_final_lag_seconds`, `speech_gap_seconds_total{reason}`, `interpreter_translation_lag_seconds{language_group}`, `interpreter_translations_total{outcome}`, `interpreter_active_language_groups`, `interpreter_tts_backlog_seconds`, `interpreter_caption_delivery_total{outcome}`, `interpreter_caption_skew_seconds`, `speech_provider_errors_total{provider,code}`, `speech_consent_denied_total{reason}`. Only bounded locale/model/provider enums; no room/user/segment IDs as metric labels. Logs metadata and trace IDs with restricted access; OTel spans per utterance/window/translation task and async links, never every RTP frame. Dashboards: speech coverage/lag, translation delay, viewer fanout, provider usage/cost, GPU, consent revocation, normal voice QoE. Alerts to `alert-media` (sustained lag/coverage/fanout), `alerts-infrastructure` (capacity), `alerts-services` (background jobs), `alerts-security` and critical per policy (confirmed unauthorized capture/delivery). Alert on user symptoms and enough sample volume, no per-utterance Slack spam. Runbooks for provider outage, consent violation, fanout storm, stale language groups, timing skew and cost spike. External watchdog reuse existing monitoring.

## 14. Evaluation, load testing and acceptance

### 14.1 Quality gates

| Capability | Metric / proposed gate |
|---|---|
| Vietnamese/English ASR | WER/CER per corpus with documented tokenization; benchmark baseline before threshold |
| Code-switch and terminology | Named term accuracy, mixed language and number preservation |
| Translation | Human adequacy/fluency, meaning/negation accuracy, COMET/chrF optional; no model judge alone |
| Critical details | ≥ .98 exact number/date/negation preservation on curated evaluation, provisional |
| Captions | Segment coverage, speaker-track mapping, P95 lag, revision flicker and skew |
| TTS | Intelligibility, audio clipping, queue lag, synthetic labeling and user acceptance |
| Security | Zero unauthorized capture/delivery in negative tests; not guarantee of universal safety |
| Cost | Cost per successful caption-minute and translated-language-minute |

Golden bilingual dataset: Vietnamese accents, English accents, technical jargon, Vietnamese-English code-switch, slang, names, numbers/dates, noise, overlapping speech, shared mic, silence, reconnect. Use licensed/synthetic or consented test recordings. Translation evaluation includes natural conversation, gaming, classroom, research and non-IT community. Human bilingual raters and documented sample sizes; don't set unsupported universal accuracy claims. Regression per provider/model/version, glossary and prompt. For TTS compare neutral voice quality, not identity imitation.

### 14.2 Functional, security & reliability tests

- Start/decline/withdraw; user enters mid-room, leaves/rejoins, changes purpose, provider policy changes, stale capture epoch, fenced worker, private channel revoked. No audio processed before required grant. Verify recipient access on reconnect, history join boundary and language topic switch.
- Partial → final → correction, delayed/reordered segment, duplicate delivery, track replacement, clock drift, packet loss and gaps, muted track, synthetic track exclusion. Client never merges unrelated speech or displays stale language after switch.
- Translation single-flight: 100 viewers same locale produce one eligible translation job per final segment/scope; 10 locales produce ≤10 jobs plus bounded retries. Verify no cross-room reuse and original passthrough.
- Model failure, rate limit, overload, slow viewer, provider timeout, worker crash, grant authority outage, AI-11 durable sink outage; human voice still operates, no fail-open. No audio/text payload in logs or general event bus.
- HLS/LL-HLS if implemented: playback lag, seek, discontinuity, co-host source timestamps, locale change; measure presentation skew. Disable path if no actual clock mapping.
- 1→10→100 rooms, then 1,000 simulated load if earlier gates pass, mix 5/10 tracks and concurrent speech, 2h soak. Broadcast 100→1k→10k simulated subscribers with active language distribution; measure fanout CPU/bandwidth and model jobs independently. Test Voice Memory, media and creative jobs competing for resources. Capacity numbers derived from benchmark, not assumptions.
- Browser E2E Chrome/Edge/Firefox/Safari supported versions, mobile accessibility, muted/paused/degraded UI, captions and source toggles, autoplay, language selection, reduced motion. Test real SDK versions; no claim all devices support optional TTS or PiP without test.
- Test observability pipeline with synthetic failures and routing; run scoped Nx targets; report skips and exact environment, no real production user recording.

## 15. Delivery roadmap & deployment safety

| Stage | Deliverable | Exit gate |
|---|---|---|
| A | Repo audit + shared speech contract with AI-11 | ADR approval, consent/ACL design |
| B | Original captions for authorized room, VI/EN benchmark | capture race tests and latency baseline |
| C | Per-language translation, fanout, live UX | quality gates and group scaling |
| D | Voice Memory shared STT sink, upload/voice message STT | purpose isolation, no duplicate inference |
| E | Livestream captions incl timeline sync | player skew and broadcast load tests |
| F | Optional translated TTS, more languages | voice license, delay/queue/echo tests |

Local-first provider adapters and test fixtures; choose local or approved cloud engine by benchmark. Rollout flags per community/mode/locale, canary and independent kill switch for capture/translation/TTS. Disable AI without interrupting voice. Retain current authorized data for deletion/read according to policy, no destructive migrations. Infra changes require human approval per AGENTS.md; no auto deploy or AWS mutations. Model upgrades canary and rollback pinned versions; quality regression blocks release.

## 16. Repository Alignment Gate — Claude Code

Read `AGENTS.md`, `CLAUDE.md`, `apps/web/AGENTS.md`, current repository map, architecture drift, accepted ADR register, actual Media Control/Broadcast/LiveKit/Realtime implementation, permission evaluator, Cognito/gateway, existing AI foundation, observability and event contracts. Compare AI-11 and AI-9 companion docs first. Audit actual LiveKit SDK capabilities for per-track subscription, room participant token grants, admission, text streams, reconnect, E2EE and HLS timeline if present. Verify non-human participant identity and lease semantics. Check current provider registry, dependency versions, model licenses and local GPU capability; no secret reads.

Produce audit matrix `requirement | actual source path/symbol | IMPLEMENTED/PARTIAL/PLANNED/CONFLICT | reuse/change | risk | verification | ADR needed`. Do not treat planned target as actual architecture. Decide ownership before schema/API changes. Review whether consent/purpose models already exist; reuse and migrate forward rather than duplicate. No new deployable without accepted ADR, no permission bit collision, no cross-schema access. Resolve any shared-contract drift between AI-10/11/9. Ask owner to approve consent policy, provider transfer, retention, language/TTS budgets and feature scope. Adjust this document as necessary and explain decisions. Implement vertical slices with real data, no mock production workflows; use tests/fixtures in local only. Run appropriate Nx targets and report actual results, skips, benchmark and limitations. Production-readiness requires evidence.

## 17. Technical references

Public documentation supports capability choices; all GLITCH schemas, target SLOs and capacity estimates are proposals, not measured vendor guarantees. Verify SDK/model versions and licensing when implementing.

- LiveKit media tracks: https://docs.livekit.io/transport/media/
- LiveKit realtime media/data: https://docs.livekit.io/frontends/build/media-data/
- LiveKit transcription streams: https://docs.livekit.io/agents/multimodality/text/
- LiveKit participant management: https://docs.livekit.io/intro/basics/rooms-participants-tracks/participants/
- LiveKit ASR adapters: https://docs.livekit.io/agents/models/stt/
- LiveKit cascaded pipelines: https://docs.livekit.io/agents/models/pipelines/
- LiveKit E2EE with agents: https://docs.livekit.io/transport/encryption/agents/
- faster-whisper batch/VAD: https://github.com/SYSTRAN/faster-whisper
- OpenTelemetry messaging: https://opentelemetry.io/docs/specs/semconv/messaging/messaging-spans/
- OWASP prompt injection: https://cheatsheetseries.owasp.org/cheatsheets/LLM_Prompt_Injection_Prevention_Cheat_Sheet.html

Companions: `GLITCH_AI-11_Voice_Memory_Master_Design.md`, `GLITCH_AI-09_Lens_Connected_Knowledge_Master_Design.md`.

## 18. Trạng thái triển khai (audit 2026-12-03, GL-ADR-062)

Code quyết định; bảng dưới đây ghi lại những gì đã có thật trên nhánh `feat/ai-interpreter`.

| Yêu cầu | Nơi trong code | Trạng thái |
|---|---|---|
| Service riêng cho AI-10 (không gộp với AI-9/AI-11) | `services/interpreter` (uv workspace, `glitch_ai`), API :8097, metrics :9197, worker :9297 | IMPLEMENTED |
| Dịch tin nhắn sang ngôn ngữ trong hồ sơ (`locale` của Identity `/me`) | `application/translate_message.py`, `POST /v1/translate` | IMPLEMENTED (vi/en) |
| Quyền đọc tin do Messaging quyết định (token của chính người đọc) | `adapters/outbound/clients.py` | IMPLEMENTED; không đọc được → 404 |
| Đồng ý AI của community, opt-out theo kênh | Community `Check` + `ListChannels` | IMPLEMENTED; DM được phép |
| Chống prompt injection, từ chối đầu ra đáng ngờ | `application/translator.py` (few-shot, retry dạng trích dẫn, `suspect()`) | IMPLEMENTED; trả 503 thay vì bản dịch sai |
| Cache bản dịch theo version tin nhắn | Redis `interp:tr:*`, TTL 24 h | IMPLEMENTED |
| Đọc to (bản dịch hoặc bản gốc) | Web `lib/interpreter/speech.ts` (`speechSynthesis` của trình duyệt) | IMPLEMENTED; không có TTS phía server |
| Phiên phụ đề voice, đồng ý của mọi người trong phòng | `domain/session.py`, `application/sessions.py`, bảng `interpreter.*` (CAS theo `version`, biên nhận consent) | IMPLEMENTED |
| Capture chỉ micro của người đã GRANTED, danh tính AI ẩn | Media `aicapture.go` (token ẩn, chỉ subscribe), worker `adapters/speech/capture.py` | IMPLEMENTED |
| STT cục bộ | faster-whisper `small` int8 CPU, VAD năng lượng, lọc ảo giác | IMPLEMENTED; trễ khoảng 3 s cho 4–5 s lời nói |
| Phụ đề gốc và bản dịch theo người nghe | Redis Streams + SSE `/v1/speech/sessions/{id}/captions`, web `/api/bff/captions` | IMPLEMENTED |
| Không lưu lời nói | Stream có TTL 600 s, `retention: NONE` | IMPLEMENTED |
| Quan sát | `rules/interpreter.yml` (3 alert), runbook, dashboard | IMPLEMENTED |
| Stage D: sink STT dùng chung với AI-11 | `glitch_ai/speech/contract.py` (hợp đồng segment chung) | PARTIAL; AI-11 là service riêng, chưa triển khai |
| Stage E: phụ đề livestream (HLS) | — | PLANNED |
| Stage F: TTS dịch phía server, thêm ngôn ngữ | — | PLANNED |

### Điều chỉnh so với bản thiết kế

- **Ngôn ngữ:** chỉ vi và en. Ngôn ngữ khác trong hồ sơ trả về `422 language_unsupported`, kèm liên kết sửa hồ sơ.
- **Đồng ý của phiên voice:** chặt hơn đề xuất. Chỉ cần một người từ chối hoặc rút lại là phiên kết thúc. Người mới vào chưa quyết định thì phiên tạm dừng, và `capture_epoch` mới loại bỏ các segment cũ.
- **Người nghe:** chỉ người đã đồng ý mới được nghe phụ đề. Phần phát lại khi kết nối không có nội dung trước thời điểm họ đồng ý.
- **Mô hình:** Ollama `qwen2.5` 7B dùng chung GPU với WorldSeed, nên khi GPU bận một bản dịch có thể mất 5–10 s. Đánh giá nhỏ: 9/10 câu đúng.
- **Chưa kiểm:** `web:build` và E2E trên trình duyệt với đăng nhập Cognito thật. Capture đã được kiểm trên một SFU LiveKit thật dựng riêng để test.

Contract: [`contracts/interpreter-api.md`](../../../contracts/interpreter-api.md).
