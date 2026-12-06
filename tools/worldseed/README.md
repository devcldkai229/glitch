# GLITCH WorldSeed Starter

Bộ khung dữ liệu synthetic production-like cho GLITCH. Chưa dùng để train AI; dành cho UI, database, RBAC, Search/Ask, notification, subscription và performance test local.

## Những gì đã có
- 49 topic packs theo catalog đề xuất 26/10, 98 community concepts VI/EN.
- 110 hội thoại tổng hợp / 458 lượt tin, bao gồm VI, EN, VI-EN, JA, KO, ZH, TH, ES. Đây là ví dụ **chưa được review bởi người bản ngữ**, không phải dữ liệu vận hành cuối. 98 session ngắn có 4 lượt; toàn bộ 458 lượt dưới 80 ký tự. Không dùng corpus nhỏ này để nhân bản thành 2,4 triệu messages.
- Adult persona/style profiles (18–24 đến 60+), metadata riêng không phải DB fields.
- JSON config S/M/L, distributions và schema nguồn conversation.
- Validator Python stdlib cho cấu trúc corpus; báo cáo đã chạy. Không xác nhận naturalness, ACL, schema migration hay benchmark.
- Bản gốc yêu cầu seed và prompt Claude Code chi tiết.

## Chạy thử
Từ thư mục này:

```sh
python tools/validate_starter.py --report reports/starter-validation.json
```

Không cần cài thư viện, không gọi network, không nạp DB. `configs/m.json` là mục tiêu 50K users / 4.2K communities / 35K channels / 2.4M messages. M/L chưa sinh; các giá trị trong config là targets.

## Cách đưa Claude Code làm tiếp
1. Copy cả thư mục vào repo (gợi ý `tools/worldseed/`; Claude cần audit tooling hiện tại và tránh trùng seed system).
2. Đưa Claude nội dung `CLAUDE_CODE_IMPLEMENTATION_PROMPT.md`, yêu cầu đọc toàn bộ pack và migrations thật.
3. Claude triển khai engine, schema mapping, tests và pilot review 20K messages. Review sample trước khi mở rộng M. Không cho agent lặp corpus để đạt số lượng hoặc tự chạy paid API.
4. Chỉ sau khi xác nhận chất lượng, chạy generation M và nạp vào DB local đã được duyệt. Search rebuild theo repo. Không tạo tài khoản trên dịch vụ trả phí nào (Cognito đã bị gỡ theo GL-ADR-065).

## Phân tách thư mục
`corpus/` nguồn sinh dữ liệu; `world/` dữ liệu mô phỏng trung gian (planned); `operational/` xuất schema đã audit (planned); `evaluation/` search/RAG/ACL test (planned); `assets/` asset manifest/binaries (planned); `reports/` quality report; `schemas/` hợp đồng nguồn. `docs/GENERATION_CONTRACT.md` quy định precedence. Không có loader hoặc full generator trong starter; đây là phần Claude sẽ triển khai.

## Engine đã triển khai (`uv run --no-sync worldseed --out E:\glitch-worldseed <lệnh> --profile S|M`)

| Lệnh | Việc | Ghi chú |
|---|---|---|
| `plan`, `sessions` | Dựng world tất định và lịch phiên | Không LLM, không DB |
| `generate` | Sinh hội thoại bằng Ollama local, có journal để resume | Không bao giờ gọi API trả phí |
| `materialize` | World + journal → dòng theo từng owner schema, manifest có sha256 | Offline |
| `load` / `unload` | `COPY` vào container local trong allowlist / xoá đúng các dòng của manifest | Cần `--confirm`; preflight chặn nạp chồng và trùng handle/slug |
| `validate` | Kiểm toàn vẹn chỉ đọc: tham chiếu chéo schema, bộ đếm, ACL theo thời gian | Thoát mã 1 nếu có vi phạm |
| `audit` | Sinh `docs/schema-mapping.md` và `schemas/db-schema.json` từ schema thật | Chỉ đọc |
| `report` | `reports/generation.json`: khối lượng, độ dài, kiểu viết, lượt bị loại | `human_review: NOT_RUN` |
| `golden` | `reports/golden.jsonl`: câu hỏi Search/Ask từ fact, kèm đáp án cũ | Cờ `answerable` theo tin thật |
| `accounts plan\|subs\|unbind` | Tài khoản đăng nhập cho persona, tạo thẳng trong Identity (GL-ADR-065, không còn Cognito): `--count` tối đa 1.000, `--all` cho mọi profile còn đăng nhập (trừ DELETED); `subs` ghi id đăng nhập (giữ sub cũ nếu có) | Owner chạy `go run ./cmd/migrate-accounts` của Identity với `WORLDSEED_DEMO_PASSWORD` (chỉ DB local, một transaction, có `-dry-run`) |

Kiểm tra: `pnpm exec nx run worldseed:lint|typecheck|test-unit|build`.
