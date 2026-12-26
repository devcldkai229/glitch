# 07 · Livestream: một người phát, nhiều người xem

> **Trạng thái:** IMPLEMENTED: GL-ADR-040, 041, 044, 045, 048 (GL-ADR-012 với OME đã được thay thế).
> **Code:** `services/broadcast` (Broadcast Control), `services/media` (Media Control, phòng LiveKit), `services/realtime/internal/live` (live lane), `deploy/{livekit,mediamtx,hls-edge}`.

## 1. Bài toán

GLITCH Live cho phép một host (cộng tới 8 người trên "sân khấu") phát hình cho hàng nghìn người xem, kèm chat, thả tim và tặng quà.

Hai thế giới video rất khác nhau:

| | Gọi video (thoại, sân khấu) | Phát cho đông người xem |
|---|---|---|
| Độ trễ cần | < 300 ms (để nói chuyện) | 2–5 s chấp nhận được |
| Số người | vài người | hàng nghìn |
| Công nghệ phù hợp | WebRTC qua SFU | HLS qua HTTP và CDN |
| Chi phí mỗi người | cao (kết nối hai chiều, server giữ trạng thái) | rất thấp (tải file tĩnh, cache được) |

Đưa 10.000 người xem vào phòng WebRTC thì SFU sập. Phát HLS cho người trên sân khấu thì họ không nói chuyện được với nhau. **Cần cả hai, và một cây cầu ở giữa.**

Các vấn đề phụ:
- Không được công bố "đang LIVE" khi người xem chưa xem được gì.
- Encoder cũ (từ lần phát trước, bị kẹt) không được ghi đè luồng mới.
- Chỉ người được phép mới tải được video (live chỉ cho thành viên community, hoặc chỉ cho bạn bè).
- Encoder chết giữa chừng thì không để buổi live "treo" ở trạng thái LIVE mãi.

## 2. Khái niệm

- **SFU (Selective Forwarding Unit):** máy chủ WebRTC nhận luồng của mỗi người và chuyển tiếp cho những người khác, không trộn. **LiveKit** (tự host) là SFU của GLITCH, dùng cho phòng thoại và sân khấu.
- **Egress (LiveKit):** chạy một Chrome headless "xem" phòng, ghép các khung hình thành một video (RoomComposite), rồi đẩy ra ngoài bằng RTMP. Đây là cây cầu từ WebRTC sang thế giới phát sóng.
- **RTMP:** giao thức đẩy luồng truyền thống (OBS và các nền tảng livestream đều dùng).
- **MediaMTX:** server media nhận RTMP và xuất ra **HLS**.
- **HLS / LL-HLS:** video được cắt thành các đoạn nhỏ (segment), kèm danh sách phát `.m3u8` (manifest). Người xem tải manifest rồi tải từng đoạn qua HTTP bình thường. **LL-HLS** (Low-Latency HLS) dùng đoạn nhỏ hơn (part) để giảm độ trễ xuống vài giây. Trình duyệt phát bằng `hls.js`.
- **ABR (Adaptive Bitrate):** nhiều chất lượng (360p, 720p), một *master manifest* liệt kê chúng; player tự chọn theo băng thông.
- **Edge cache:** máy chủ cache trước origin, như một CDN thu nhỏ (`deploy/hls-edge`). Nghìn người xem cùng một đoạn thì origin chỉ phục vụ một lần.
- **Playback grant:** "vé xem" ngắn hạn (10 phút) do Broadcast Control ký, gắn với buổi live và người xem. MediaMTX hỏi Broadcast Control để kiểm vé trước khi phục vụ.
- **Generation + fence:** mỗi lần bắt đầu phát, `generation` tăng 1, và *stream key* cùng *publish secret* được tạo mới. Mọi chuyển trạng thái kèm `WHERE generation = $g`. Encoder hoặc watcher còn giữ generation cũ thì bị từ chối.

## 3. Thiết kế

### 3.1 Đường video

```
Host + cohost (trình duyệt, WebRTC)
        │  Media Control cấp token/lease cho sân khấu (context BROADCAST_STAGE, ≤ 8 người)
        ▼
   LiveKit SFU ──(phòng sân khấu)── các thành viên sân khấu thấy nhau, độ trễ thấp
        │
        │  Broadcast Control yêu cầu Egress RoomComposite
        ▼
   LiveKit Egress (Chrome headless) ──RTMP live/<stream_key>──► MediaMTX (origin)
                                                                   │ auth callback:
                                                                   │ POST /internal/v1/origin/auth
                                                                   │  ├ publish: đúng key + secret + generation?
                                                                   │  └ read:    playback grant hợp lệ?
                                                                   ▼
                                                    LL-HLS (index.m3u8, master.m3u8 ABR)
                                                                   ▼
                                                    HLS edge cache (hls.localhost)
                                                                   ▼
                                            Người xem: hls.js + ?grant=<vé 10 phút>
```

**Người xem không bao giờ vào phòng SFU.** SFU chỉ phục vụ ≤ 8 người trên sân khấu cộng Egress; mọi người xem đi đường HTTP rẻ.

### 3.2 Máy trạng thái của buổi live

```
DRAFT ──► STARTING ──► LIVE ◄──► RECONNECTING
  │           │          │            │
  ▼           ▼          ▼            ▼
CANCELLED   FAILED ◄─── (từ mọi trạng thái đang chạy)      ENDING ──► ENDED
                                                    (LIVE/RECONNECTING/STARTING → ENDING)
```

- **STARTING → LIVE chỉ khi phát được thật.** Watcher (`Tick`) dùng một grant nội bộ để tải `index.m3u8` từ origin. Có manifest với segment thì mới `MarkLive`. Quá 90 giây (`StartTimeout`) mà vẫn chưa phát được thì FAILED, kèm lý do. Không bao giờ "giả" LIVE.
- **Guarded update kèm generation:** `UPDATE … WHERE id = $1 AND generation = $g AND state = 'STARTING'`. Chạy nhiều watcher song song (nhiều replica) vẫn an toàn.
- **Reconcile:** watcher thấy composite đã dừng (encoder chết) trong khi trạng thái vẫn LIVE/RECONNECTING thì chuyển sang ENDED. Buổi live không treo.
- **Stream key ngẫu nhiên, đổi mỗi generation, không bao giờ là id của buổi live.** Chỉ hash của publish secret được lưu.

### 3.3 Quyền xem

- Khán giả (audience) theo nguồn: `PUBLIC`, `FOLLOWERS`, `FRIENDS` cho live cá nhân; `MEMBERS` cho live community; `CHANNEL` cho live trong kênh. Kiểm bằng Identity (follow, bạn bè, chặn) hoặc Community (thành viên, quyền kênh).
- **Vé xem ngắn hạn** thay vì để MediaMTX tự hiểu quyền: MediaMTX không biết gì về community hay bạn bè; nó chỉ hỏi "vé này hợp lệ không?". Logic quyền ở đúng một chỗ.
- Vé hết hạn sau 10 phút; player xin vé mới qua BFF. Bị chặn hoặc kick thì không xin được vé mới.

### 3.4 Chat, thả tim, quà và kiểm duyệt

Toàn bộ đi qua **live lane** (xem [04 · Realtime](04-realtime.md#33-live-lane-tách-riêng-cho-livestream)):
- chat có giới hạn tốc độ và slow mode, lịch sử 12 giờ, ghim tin;
- tim gộp theo bucket 250 ms;
- quà (từ Commerce, file 06) gửi từng cái, không lấy mẫu.

Kiểm duyệt (GL-ADR-048): host bổ nhiệm moderator. Vai trò nằm trong vé lane và áp lên các socket đang mở ngay lập tức. Moderator xoá tin, ban, timeout, kick. Panel API liệt kê các lệnh đang có hiệu lực để gỡ.

### 3.5 Khám phá (Live Discovery, GL-ADR-044)

- BFF gom danh sách live đang phát, theo chủ đề (`topic_key` trên taxonomy).
- **Ảnh thumbnail** do watcher của Broadcast tự chụp: ffmpeg đọc qua edge bằng một grant nội bộ, mỗi live một dòng. Ảnh đi qua cùng đường kiểm vé, không mở đường tắt.
- Mỗi trang chỉ phát *một* preview LL-HLS tắt tiếng, không bao giờ một ghế WebRTC.

## 4. Trade-off

| Quyết định | Được gì | Mất gì |
|---|---|---|
| WebRTC cho sân khấu, HLS cho khán giả | Sân khấu nói chuyện mượt; khán giả rẻ, scale bằng cache | Khán giả trễ vài giây so với sân khấu |
| LiveKit Egress (Chrome headless) làm cầu nối | Ghép nhiều người lên một khung có sẵn | Tốn CPU (mỗi live một Chrome); máy dev quá tải khi nhiều live (R-07, có `LIVE_MAX_CONCURRENT`) |
| MediaMTX tự host thay vì Amazon IVS | Không tốn phí, chạy local | Tự vận hành; local không có CDN thật |
| Chỉ LIVE khi manifest phát được | Không bao giờ quảng cáo một live đen màn hình | Mất ~vài giây trước khi hiện "LIVE" |
| Generation + fence + stream key mới mỗi lần | Encoder cũ không ghi đè luồng mới | Thêm cột, thêm điều kiện ở mọi câu cập nhật |
| Vé xem 10 phút qua auth callback | Quyền ở một chỗ, thu hồi trong ≤ 10 phút | Mỗi lượt xem mới có một callback (cache được) |
| Live lane riêng | Bão tương tác không ảnh hưởng chat thường | Thêm một process và một Redis |

## 5. Phương án đã loại

- **OME (OvenMediaEngine) theo GL-ADR-012:** được thay bằng LiveKit + MediaMTX (GL-ADR-040) vì LiveKit đã có cho phòng thoại; dùng chung một SFU.
- **Đưa người xem vào phòng LiveKit:** không scale; SFU giữ trạng thái cho từng người.
- **Amazon IVS:** dịch vụ tốn phí, cần AWS thật (GL-ADR-006).
- **Công bố LIVE ngay khi bấm "Phát":** người xem vào thấy màn hình đen. Loại.

## 6. Khi có sự cố

| Sự cố | Kết quả |
|---|---|
| Egress không lên trong 90 s | FAILED kèm lý do; host thấy lỗi, không có live "ma" |
| Encoder chết giữa chừng | Watcher thấy composite dừng → ENDED |
| Hai watcher cùng chạy | Guarded update theo generation: chỉ một lần chuyển |
| Người xem bị chặn hoặc kick | Không xin được vé mới; vé cũ hết hạn trong ≤ 10 phút; lane cắt socket ngay |
| Bão tim | Gộp bucket 250 ms |
| Máy dev quá tải | Giới hạn số live đồng thời (`LIVE_MAX_CONCURRENT`) |

## 7. Giới hạn

- Local không có CDN thật; mọi số đo chỉ đúng với môi trường local.
- Egress chạy Chrome headless, cần mạng tới LiveKit (`host.docker.internal` trên Docker Desktop).
- Replay (ghi hình): schema có bảng đồng ý ghi hình của từng người trên sân khấu, nhưng luồng replay chưa được kiểm thử đầu-cuối (PARTIAL).
