# GLITCH Live: mốc hiệu năng local (M7)

Ngày đo: 2026-11-30. Nhánh `feat/community-redesign`. Mọi con số dưới đây đo trên **một laptop**, không phải hạ tầng thật. Đọc mục "Giới hạn" trước khi dùng số để hứa với ai.

## 1. Môi trường và phương pháp

- **Máy:** i9-14900HX (24 nhân / 32 luồng), 31,6 GB RAM, Windows 11. Docker Desktop (WSL2) được cấp 16 GB.
- **Chạy chung trên máy này:**
  - toàn bộ stack GLITCH (13 service Go chạy bằng binary build sẵn, Postgres, Redis, LiveKit, Egress, MediaMTX, edge nginx, Traefik);
  - Next dev, VS Code, Chrome;
  - một dự án khác (`warotrans`).
- **Nguồn phát:** host thật dùng Chromium headless với camera giả, đi đúng đường của người dùng: LiveKit stage → Egress RoomComposite → RTMP → MediaMTX.
- **Bộ tạo tải** (`tools/load`):

  | Công cụ | Dùng để đo |
  |---|---|
  | k6 v2.4.0 | xin quyền xem, gửi quà, trình phát HLS |
  | `wsswarm` (Go) | WebSocket chat. k6 tốn khoảng 0,6 MB mỗi kết nối nên không lên được vài nghìn |
  | `guard.py` | cầu chì: dừng tải khi CPU > 90% trong 8 giây hoặc RAM trống < 3 GB. Đã ngắt nhiều lần, máy không treo lần nào |

- **Token:** 40 tài khoản demo đăng nhập thật qua Identity và Cognito. Không có tài khoản giả.
- **Dữ liệu test:** buổi live có tiền tố tên `LOADTEST`, sau mỗi đợt được xoá bằng `tools/load/cleanup.py`. Lượt quà thử thì không xoá được vì sổ cái Flares chỉ cho ghi thêm (bất biến của thiết kế).
- **Percentile:** P95/P99 lấy theo từng loại thao tác. Riêng chat chỉ tính ở trạng thái ổn định, sau khi mọi kết nối đã vào phòng.

## 2. Kết quả

### 2.1 Xin quyền xem (playback grant + vé live lane)

| Tải | Playback P50 / P95 / P99 | Ticket P95 / P99 | Lỗi | CPU máy |
|---|---|---|---|---|
| 50 lượt/giây | 5,6 / 7,6 / 9,4 ms | 5,3 / 6,5 ms | 0% | 34% |
| 200 lượt/giây | 4,8 / 6,4 / 8,1 ms | 4,9 / 6,0 ms | 0% | 36% |
| 500 lượt/giây | 4,9 / 6,9 / 8,7 ms | 5,4 / 6,8 ms | 0% | 61% |
| 1000 lượt/giây | cầu chì ngắt (CPU cả máy 100%) | | | |

Mục tiêu thiết kế cho watch admission là P95 250 ms / P99 600 ms: **đạt, dư rất nhiều**.

**Đã sửa trong lúc đo:**
- **Trước:** hạn mức Traefik tính theo IP, 100 yêu cầu/giây. Ở 200 lượt/giây có 70% yêu cầu bị trả 429. Ngoài đời, cả khán phòng đi qua NAT của nhà mạng cũng sẽ bị chặn y như vậy.
- **Sau:** hạn mức tính theo bearer token (100/giây, burst 200), cộng một lớp giới hạn theo IP (2000/giây).

### 2.2 Chat qua live lane (một phòng, 20 người gửi, mỗi người 2 giây một tin)

| Kết nối | Cách phát | P50 / P95 / P99 | Lượt tin đến người xem/giây | Ghi chú |
|---|---|---|---|---|
| 1.000 | mỗi tin một lần ghi socket | – / 19 / 27 ms | 7.800 | lane khoảng 6 lõi |
| 1.500 | mỗi tin một lần ghi | 68 / 608 / 895 ms | 12.000 | lane 29% CPU máy (khoảng 9 lõi) |
| 2.000 | gom theo phòng, 100 ms | 99 / 177 / 190 ms | 14.000 | |
| 5.000 | gom theo phòng, 100 ms | 131 / 506 / 525 ms | 30.000 | lane khoảng 16% CPU máy, 0 lỗi |
| 2.000 qua Traefik, 2 lane | gom theo phòng | 117 / 208 / 241 ms | 13.800 | Traefik chia 808 / 902 kết nối |

**Phát hiện và tối ưu:**
- Profile pprof cho thấy 85% CPU của lane nằm trong syscall ghi socket (`WSASend` của Windows).
- **Tối ưu:** phòng từ 200 người trở lên gom mọi khung tin mỗi 100 ms thành **một** gói `{"type":"batch"}` dùng chung, nên mỗi người xem chỉ còn một lần ghi mỗi chu kỳ. Web, test và công cụ đều đã biết bóc gói này.
- **Đã thử và bỏ:** kéo dài chu kỳ theo cỡ phòng (200–300 ms). P95 tăng lên 646 ms mà không tiết kiệm đủ CPU.
- **Giới hạn:** một lane trên Windows chịu khoảng **5.000 người/node** ở P95 khoảng 500 ms. Ở 10.000 kết nối CPU cả máy lên 100%.
- **Chưa đo trên Linux** (môi trường triển khai thật), xem mục 5.

### 2.3 Video LL-HLS (một buổi live, trình phát poll mỗi giây)

| Trình phát | Đường đi | Segment P95 / P99 | Playlist P95 | Lỗi | Băng thông |
|---|---|---|---|---|---|
| 100 | thẳng MediaMTX | 5,4 / 8,8 ms | 3,9 ms | 0 | 32 MB/s |
| 300 | thẳng MediaMTX | 20 / 34 ms | 13,5 ms | 0 | 94 MB/s |
| 600 | thẳng MediaMTX | **690 / 1.040 ms** | 684 ms | 0 | 148 MB/s |
| 600 | **qua edge cache** | 3,8 / 5,2 ms | 1,6 ms | 0 | 130 MB/s |
| 1.000 | **qua edge cache** | **5,0 / 10,3 ms** | 1,7 ms | 0 | 244 MB/s (khoảng 2 Gbps) |
| 2.000 | qua edge cache | cầu chì ngắt (RAM của k6) | | | |

**Phát hiện và tối ưu:**
- Một luồng nóng đi qua một bộ ghép HLS duy nhất của MediaMTX, bị giới hạn ở khoảng một lõi.
- **Tối ưu:** thêm `deploy/hls-edge` (nginx) đứng trước MediaMTX, đóng vai CDN:
  - mọi yêu cầu xác thực bằng grant của người xem; kết quả cache 5 giây theo cặp grant và luồng;
  - nội dung cache theo khoá không chứa grant và dùng chung cho mọi người xem;
  - `proxy_cache_lock` chống dồn dập khi cache miss.
- **Lỗi bảo mật bắt được trong lúc làm:** khoá cache xác thực ban đầu dùng `$arg_grant`. Bên trong subrequest, biến này rỗng, nên câu trả lời của người này có thể bị dùng cho người khác. Đã chuyển sang `$request_uri`, và test có thêm các ca không grant, grant sai, ngay sau một lần hợp lệ.

### 2.4 Gửi quà Flares (30 lượt/giây trong 40 giây)

| Kết quả | Số đo |
|---|---|
| P50 / P95 / P99 | 10,1 / 13,6 / 16,4 ms (mục tiêu P95 500 ms) |
| Ghi sổ thành công | 742 lượt |
| Bị từ chối đúng vì hết credit | 458 lượt |
| Lỗi | 0 |

Bất biến sau tải:
- 0 giao dịch lệch;
- 0 ví người dùng âm;
- 0 lần ghi sổ trùng.

Hai ví PLATFORM không giữ số dư lưu sẵn: đó là thiết kế, để tránh một dòng "nóng" bị khoá mỗi lần gửi quà.

### 2.5 Truy vấn nóng (EXPLAIN ANALYZE, BUFFERS)

DB dùng xong bỏ (`tools/load/perfdb.py`) với dữ liệu tổng hợp: 200 nghìn buổi live, 600 nghìn lệnh kiểm duyệt, 1 triệu lượt gửi quà, 2 triệu bút toán. Bộ truy vấn nằm ở `tools/load/explain-live.sql`.

| Truy vấn | Trước | Sau |
|---|---|---|
| ChatBanned (vé chat) | 27,4 ms (quét 12k dòng; index một phần không khớp vì thiếu `UNBAN_CHAT`) | 0,06 ms nóng / 1,4 ms lạnh, index-only |
| WatchBans (xem / origin, cache 3 giây) | 13,6 ms (sắp xếp 4k dòng) | 13,3 ms, index-only, không sắp xếp. Phải đọc mọi lệnh cấm xem của buổi; có cache |
| GetByStreamKey, Get, ListLive, Running | | 0,03–1 ms |
| Idempotency, khoá ví, biên lai, quà của một buổi | | 0,03–0,25 ms |

Migration: `services/broadcast/migrations/00005_moderation_latest_indexes.sql`.

### 2.6 Mở rộng ngang và chịu lỗi

- **2 Broadcast (cổng 8093 và 8193) và 2 live lane (8095 và 8195) sau Traefik**, có health check 2 giây.
- **Vé chat** trỏ `ws://live.localhost/live/ws`, Traefik chia đều cho các lane. Một phòng trải trên nhiều node nhờ `redis-live`.
- **Tắt lane 1 giữa chừng:** 300 kết nối mới đều vào lane 2, 0 lỗi, P95 104 ms. Người đang ở lane chết thì rớt kết nối; web tự nối lại bằng vé mới.
- **Tắt cứng Broadcast 1** khi đang 100 lượt xin quyền xem mỗi giây:
  - không có retry: 2,07% lỗi;
  - có middleware `retry` (thử lại một lần khi lỗi mạng): **0,85%**. Đó là các yêu cầu đang xử lý dở đúng lúc tiến trình bị giết cứng. Khi tắt êm (SIGTERM), server xử lý xong rồi mới thoát, nên không mất yêu cầu nào.
- **3.000 kết nối chat qua Traefik:** CPU cả máy 100%, P95 3,2 giây. Lớp proxy L7 cộng với chuyển mạng Windows ↔ WSL2 của Docker Desktop là nghẽn. Lane không phải nghẽn: khi nối thẳng, một lane chịu được 5.000 kết nối.

### 2.7 Đổi khác về sản phẩm, đi kèm

- **Đuổi người xem (`BAN_WATCH`)** có hiệu lực ngay:
  - player WebRTC bị gỡ sau 0,15 giây;
  - grant HLS cũ bị từ chối sau tối đa 3 giây (cache cấm theo instance), cộng tối đa 5 giây cache xác thực ở edge;
  - không cấp lại vé hay grant mới.
- **ABR:** MediaMTX mã hoá thêm 540p và 360p (theo cạnh ngắn, nên khung dọc vẫn dọc). Master gồm 720×1280 (khoảng 3,0 Mbps), 540×960 (0,76 Mbps) và 360×640 (0,5 Mbps).
- **Khung dọc** cho đường HLS: Egress dựng 720×1280 cho buổi PORTRAIT, không còn cắt từ khung 16:9.
- **`LIVE_MAX_CONCURRENT`** (mặc định 4 trên máy local): quá giới hạn thì trả 503 `capacity` thay vì làm Egress đói CPU.
- **Cách chạy service:** `run-all` build binary rồi chạy thẳng, bỏ lớp PowerShell và `go run` cho mỗi tiến trình. RAM trống tăng từ 2,5 lên 5,6 GB.

## 3. Mô hình sức chứa: 1 người live, 100 nghìn người xem, nhiều phòng như vậy

Đây là **ngoại suy từ số đo cho mỗi node**, chưa phải số đo 100 nghìn thật. Công thức theo thiết kế §11: sức chứa đo được mỗi node × 70% headroom, cộng N+1.

| Thành phần | Đo được mỗi node (laptop) | Cho 100 nghìn người xem một phòng |
|---|---|---|
| Video HLS | edge: ≥ 1.000 người, P95 5 ms; nghẽn ở bộ tạo tải | Băng thông: 100k × khoảng 1,5 Mbps trung bình (ABR, nhiều máy di động ở 360p/540p) ≈ 150 Gbps. **Cần CDN**. Origin chỉ phục vụ mỗi segment một lần cho mỗi edge, nên không đổi theo số người xem |
| Chat / reaction | lane Windows khoảng 5.000 người / node (P95 khoảng 500 ms) | khoảng 20 node Windows + N+1 (Linux nhiều khả năng ít hơn hẳn, xem mục 5). Một phòng trải nhiều node qua `redis-live` |
| Xin quyền xem | ≥ 500 lượt/giây, P95 7 ms (cùng máy với mọi thứ) | Đột biến 100 nghìn người vào trong 60 giây ≈ 1.700 lượt/giây, tức khoảng 4–6 bản sao Broadcast cùng gateway-auth |
| WebRTC dưới 1 giây | 100 người / phòng (ngưỡng), dưới 0,2 giây | Chỉ dành cho 100 người đầu tiên; phần còn lại dùng LL-HLS khoảng 2,3 giây |
| Gửi quà | 30/giây, P95 14 ms (giới hạn bởi credit thử) | Mỗi lượt khoá ví người gửi; ví nền tảng không bị khoá nên không có điểm nóng |
| Egress | khoảng 1 lõi Chrome + khoảng 1 lõi ffmpeg ABR cho mỗi buổi | Nhiều phòng: số buổi đồng thời ≈ số lõi dành cho encoder chia 2. Đặt `LIVE_MAX_CONCURRENT` theo con số đó |

## 4. Giới hạn của phép đo (đọc kỹ)

- **Một laptop chạy cả server lẫn bộ tạo tải.** Mọi trần ở trên (1.000/s xin quyền xem, 5.000 chat, 1.000 trình phát HLS) đều là trần **của máy**, không phải của từng thành phần.
- **Windows làm chi phí ghi socket của lane cao bất thường.** Docker Desktop thêm một lớp chuyển mạng. Môi trường triển khai thật là container Linux.
- **Không có CDN.** Edge nginx chỉ mô phỏng hành vi cache, không mô phỏng mạng toàn cầu.
- **Chưa làm các test trong thiết kế §11:**
  - test chịu tải liên tục 4–24 giờ;
  - đột biến gấp 10 lần ("raid");
  - Redis hoặc SQS sập;
  - Egress sập giữa chừng (mới thấy ngẫu nhiên, xem mục 6);
  - nhiều vùng địa lý.
- **Chưa đo các thông số phía người xem:** thời gian khung hình đầu và độ trễ glass-to-glass P50–P99. Chỉ có vài lần đo đơn lẻ (LL-HLS khoảng 2,3 giây, WebRTC dưới 0,2 giây).
- **Phát hiện chưa sửa:** khi host rớt mạng, Egress dừng với "Source closed" và buổi phát **kết thúc luôn**, không qua RECONNECTING. Thiết kế yêu cầu có thời gian chờ host nối lại.

## 5. Đo lane trên Linux (cần người chạy)

Lệnh này dùng `services/realtime/.env` để lấy `LIVE_GRANT_SECRET`. Agent không được đọc file đó nên cần bạn tự chạy:

```powershell
# Build (agent đã build sẵn ra E:\glitch-tools\load\linux\{live,wsswarm})
docker run -d --rm --name glitch-live-lane --network glitch --env-file services/realtime/.env `
  -e REDIS_LIVE_URL=redis://glitch-redis-live:6379/0 -e LIVE_PORT=8095 -e HTTP_BIND= -e WS_ALLOWED_ORIGINS=* `
  -v E:/glitch-tools/load/linux:/w:ro --entrypoint /w/live redis:8.0.3-alpine
docker run --rm --network glitch -v E:/glitch-tools/load:/d --entrypoint /d/linux/wsswarm redis:8.0.3-alpine `
  -dir /d -edge glitch-traefik:80 -lane ws://glitch-live-lane:8095/live/ws -viewers 10000 -senders 20 -hold 60s -rate 300
docker stop glitch-live-lane
```

Bài này cần một phòng đang phát (`tools/load/host.py 1`) và token còn hạn (`tools/load/tokens.py 40`).

## 6. Chạy lại

```powershell
$env:WS_PASSWORD = "<mật khẩu tài khoản demo>"
uv run --no-project python tools/load/tokens.py 40
uv run --no-project --with playwright python tools/load/host.py 1                  # một phòng thật; tạo E:\glitch-tools\load\stop-hosts để tắt
uv run --no-project --with psutil python tools/load/run.py watch RATE=500 DURATION=30s
uv run --no-project --with psutil python tools/load/run.py swarm VIEWERS=5000 SENDERS=20 EVERY=2s HOLD=60s RATE=250
uv run --no-project --with psutil python tools/load/run.py hls PLAYERS=1000 HOLD=40
uv run --no-project --with psutil python tools/load/run.py gifts RATE=30 DURATION=40s
python tools/load/perfdb.py up; python tools/load/perfdb.py seed; python tools/load/perfdb.py sql tools/load/explain-live.sql; python tools/load/perfdb.py down
uv run --no-project python tools/load/cleanup.py                                   # xoá dữ liệu test (tiền tố LOADTEST)
```

Kết quả nằm ở `E:\glitch-tools\load\results` (bản tóm tắt k6 hoặc swarm dạng JSON, kèm CPU/RAM dạng CSV).
