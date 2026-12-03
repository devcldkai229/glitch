# Voice Memory — benchmark nhiều phòng

Chạy lại: `uv run --frozen voice-memory-cli bench --wav <16kHz mono> --rooms 1,3,5 --script meeting.json --channels ch:comm,... --users a,b,c`
(xem `src/voice_memory/bench.py`). Lệnh dùng provider đang cấu hình (Meta trước, local dự phòng) và tự xoá các phiên đã tạo.

## Kết quả 2026-12-03 (máy dev: RTX 4060, 1 worker, `WORKER_MAX_SESSIONS=4`)

**Speech** (mỗi phòng 6 câu × 5 s, phát theo thời gian thực, STT `meta:muse-voice-transcribe-1.0`):

| Phòng | Câu | Lỗi | Trễ p50 | Trễ p95 | RTF | Dự phòng Whisper | Chi phí STT |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 6 | 0 | 2,11 s | 3,41 s | 0,48 | 0 | $0,0015 |
| 3 | 18 | 0 | 2,04 s | 2,58 s | 0,42 | 0 | $0,0045 |
| 5 | 30 | 0 | 1,91 s | 2,63 s | 0,40 | 0 | $0,0075 |

Trễ STT không tăng khi lên 5 phòng: STT chạy ở phía Meta, máy local chỉ gửi request. Chi phí ước tính $0,18 cho mỗi giờ audio của mỗi người nói đang được ghi.

**Phân tích và báo cáo** (cuộc họp kịch bản khoảng 13 phút, 3 cửa sổ, LLM `meta:muse-spark-1.3`; đo từ lúc kết thúc ghi tới READY):

| Phòng | READY | p50 | Max |
|---:|---:|---:|---:|
| 1 | 1/1 | 48 s | 48 s |
| 3 | 3/3 | 51 s | 54 s |
| 5 | 5/5 | 57 s | 96 s |

## Phát hiện

- **Đã sửa:** lần chạy đầu, ở mức 3 phòng có một phiên mất 189 s. Nguyên nhân: lời gọi LLM tạo báo cáo cuối chạy thẳng trong vòng lặp của worker nên lease 20 s không được gia hạn; Meta chậm hơn khi tải cao, lease hết hạn, phiên bị claim lại và làm lại từ đầu. Worker giờ gia hạn lease trong lúc chờ (`SessionRunner._keep_lease`). Sau khi sửa: max 54 s, không còn `lease lost`.
- **Giới hạn hiện tại:** một worker chỉ giữ tối đa 4 phiên (`WORKER_MAX_SESSIONS`). Phiên thứ 5 phải chờ có chỗ trống, nên max của mức 5 phòng gần gấp đôi p50. Khi có nhiều phòng hơn thì tăng biến này hoặc chạy thêm worker (lease có fence nên nhiều worker an toàn).
- **Chưa đo:** capture LiveKit và VAD (đã đo trong harness của AI-10); tải trên 5 phòng; giới hạn tốc độ của Meta khi chạy lâu.
