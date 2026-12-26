# Hiệu năng: đo, giới hạn và khi một triệu người cùng bấm

Cập nhật 2026-12-26. Trạng thái: phần §1–§4 đã có trong code (IMPLEMENTED); §5 là việc phải làm khi lên hạ tầng thật (PLANNED).

## 1. Đồng hồ bấm giờ

- **Mọi câu SQL** chạy qua `libs/go/platform/obs/pgwatch`. Nhãn `op` là tên hàm repository, lấy từ call stack nên không phải khai báo tay. Chi phí khoảng 0,2 µs mỗi câu.
- Câu nào chạy từ `SLOW_QUERY_MS` (250 ms) trở lên được ghi log `slow query`. Log không bao giờ chứa SQL, tham số hay dữ liệu.
- API có `statement_timeout` 15 giây (`DB_STATEMENT_TIMEOUT_MS`), nên một câu hỏng không giữ kết nối mãi.
- Metric: `db_query_duration_seconds`, `db_slow_queries_total`, `db_errors_total`, `db_pool_*`, `http_server_inflight_requests`, `http_server_shed_total`. Alert và cách xử lý: [runbooks.md](runbooks.md#database-slow).

Đo lại trên máy local (chỉ đọc, chạy trên bản sao của các API, dùng role DB tạm):

```bash
export PGPORT=5436
uv run --no-project --with 'pyjwt[crypto]' python tools/load/bench.py up --cache
uv run --no-project --with 'pyjwt[crypto]' python tools/load/bench.py stopwatch --n 3 --out after.json
uv run --no-project --with 'pyjwt[crypto]' python tools/load/bench.py burst 'community:/v1/me/home-index' --secs 5
python tools/load/bench.py down
docker exec -i glitch-postgres psql -U glitch -d glitch -XqAt < tools/load/explain.sql
```

## 2. Kết quả đo (2026-12-26)

Điều kiện: 500 nghìn người, 32 triệu tin nhắn, 200 client bấm liên tục cùng một địa chỉ. Client, API, Redis và Postgres đều nằm trên **một** laptop, nên chỉ dùng để so trước/sau, không phải năng lực của hệ thống thật. Mỗi số là một lần chạy 5–6 giây.

| Màn hình | Trước (req/s · p50) | Sau (req/s · p50) |
|---|---|---|
| Trang Home (`/v1/me/home-index`) | 727 · 252 ms | 2.463 · 79 ms |
| Glint Flow | 1.415 · 137 ms | 3.584 · 55 ms |
| Một Glint | 2.833 · 69 ms | 6.537 · 31 ms |
| Lịch sử một kênh | 4.022 · 48 ms | 8.050 · 24 ms |
| Danh sách thành viên | 6.712 | 13.360 · 14 ms |

- Khi một người dùng, trung vị của gần như mọi API đọc là 1–4 ms. Chậm nhất: hàng đợi báo cáo 12,6 ms, Home 6,4 ms (trước là 33 ms).
- **Trước khi sửa:** dồn tải làm `gifts` và `catalog` lỗi 100% và `notifications` lỗi 21%, vì tổng pool của các service (hơn 200) lớn hơn `max_connections` (100). Sau khi chỉnh cấu hình Postgres: 0% lỗi ở 200 client.
- **EXPLAIN** trên các dòng nặng nhất (kênh 312 nghìn tin, hộp thư 16 nghìn thông báo, trang thành viên sâu, feed người theo dõi, bảng xếp hạng): tất cả đều đi bằng index, **không cần thêm index nào**. Đắt nhất là dựng lại bảng xếp hạng toàn thời gian: 79 ms cho 387 nghìn lượt tặng, có khoá để mỗi lần chỉ một tiến trình dựng.

## 3. Khi mọi người cùng bấm một thứ

| Tình huống | Cách xử lý |
|---|---|
| Rất nhiều người cùng mở một kênh, một Glint, một cộng đồng | `platform/coalesce.Group`: ai đến trong lúc một lượt đọc đang chạy sẽ dùng chung lượt **kế tiếp**. 1.000 người chỉ tốn 2 lượt đọc, và không ai nhận dữ liệu cũ hơn so với tự đọc. Quyền xem, chặn và cảm xúc của riêng từng người vẫn kiểm riêng |
| Cache hết hạn đúng lúc đông | `coalesce.Memo` và `cachex`: trả giá trị cũ trong khi **một** lượt đọc làm mới. Giới hạn độ cũ giữ như trước |
| Cả cộng đồng mở cây kênh lần đầu | Phần chung (kênh, vai trò, quyền ghi đè) cache một lần cho mỗi cộng đồng; mỗi người chỉ đọc thêm dòng thành viên của mình. Khoá cache chứa epoch, nên đổi quyền có hiệu lực ngay khi relay xử lý event |
| Một khoá Redis quá nóng | Các lượt GET và đọc epoch trùng nhau trong một tiến trình được gộp lại |
| Quá sức thật sự | `obs.HTTP` nhận tối đa `HTTP_MAX_INFLIGHT` request (1000), phần dư nhận `503` + `Retry-After`. Lời gọi nội bộ được gấp đôi chỗ. Đo với giới hạn 100 và 400 client: phần dư bị từ chối trong vài mili giây, phần được nhận vẫn chạy khoảng 3.200 req/s |
| Cả đám đông thử lại | Web và mobile thử lại sau một khoảng **ngẫu nhiên**; WebSocket cũng vậy, và realtime có giới hạn kết nối mới |

## 4. Ghi vào cùng một dòng

Đọc chia nhỏ được, ghi vào cùng một bộ đếm thì phải xếp hàng trong Postgres. Đo bằng `pgbench` trên Postgres tạm, 40 client:

| Cách ghi | Giao dịch/giây trên **một** dòng |
|---|---|
| Bộ đếm, chờ ghi đĩa (mặc định) | khoảng 1.900 |
| Bộ đếm, `synchronous_commit = off` | khoảng 9.600 |
| Chỉ thêm dòng delta, gộp sau | khoảng 30.000 |

- **Thả cảm xúc Glint** dùng cách thứ hai. Postgres sập có thể mất phần cảm xúc của tích tắc cuối, nhưng dòng và bộ đếm mất cùng nhau nên không lệch. Bấm lặp không còn khoá dòng.
- **Tham gia cộng đồng** vẫn chờ ghi đĩa (không được mất thành viên). Bước khoá dòng cộng đồng chuyển xuống cuối giao dịch để giữ khoá ngắn nhất.
- **Theo dõi** (trigger `user_follow_stats`) và **gửi tin** (số thứ tự theo kênh) vẫn tuần tự theo từng người hoặc từng kênh. Đó là đánh đổi có chủ ý: thứ tự tin nhắn cần một nguồn duy nhất.

## 5. Một triệu người trong cùng một giây: nói thẳng

Một laptop hay một Postgres **không** phục vụ được một triệu request trong một giây. Phần đã làm bảo đảm hệ thống không sập: phục vụ phần làm được, trả lời ngay cho phần còn lại. Ví dụ, một triệu người cùng tham gia **một** cộng đồng cần ít nhất khoảng 10 phút theo số đo ở §4.

Để phục vụ thật sự ở mức đó, theo thứ tự lợi ích:

1. **Nhiều replica cho mỗi API.** API không giữ trạng thái; cache trong tiến trình có khoá theo epoch hoặc hạn ngắn.
2. **PgBouncer hoặc RDS Proxy** trước Postgres, vì số kết nối là trần đầu tiên bị chạm. Cần thử với prepared statement của pgx trước.
3. **CDN** cho ảnh, sticker và trang công khai.
4. **Read replica** cho lượt đọc chịu được trễ vài giây. Kiểm quyền và "vừa ghi xong đọc lại" vẫn phải đọc từ máy chính.
5. **Bảng delta cho bộ đếm** (dòng ba ở §4) nếu metric cho thấy một Glint thật sự chạm trần.
6. **Tách database theo service**, rồi chia messaging theo `channel_id`.

Các bước 1–4 làm tăng chi phí AWS, nên chủ dự án phải duyệt từng bước trước khi làm.

Chưa đo: tải có ghi trên hệ thống đầy đủ, tải qua Traefik và BFF, WebSocket hàng loạt, và tải từ nhiều máy. Trên Windows, 3.000 client cùng lúc làm phần lớn kết nối thất bại trước khi tới được service (service không từ chối request nào), nên con số đó không dùng được.
