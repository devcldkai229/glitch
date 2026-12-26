# Bộ eval Lens (AI-9, scale review Q1)

Mục đích: đo retrieval và câu trả lời của Quick Ask **trước** khi đổi cách tìm (ví dụ hybrid retrieval, xem ADR đề xuất), để biết thay đổi có tốt lên thật không.

## Dữ liệu: `lens-eval-v1.json`

Dữ liệu tổng hợp, viết riêng cho bộ eval này (dịch vụ giả tưởng "Relay"). Không có người, repo hay secret thật.

- `corpus`: 20 chunk từ ba loại nguồn: file đính kèm (spec PDF), repo GitHub (code, README, CHANGELOG) và trang web (runbook). Trong đó có 4 chunk gây nhiễu và 1 chunk chứa prompt injection (`c16`).
- `cases`: 27 câu hỏi.

| `expect` | Số câu | Tag |
|---|---|---|
| `ANSWERED` | 21 | `lexical` (từ khoá trùng tài liệu), `paraphrase` (diễn đạt khác), `cross-language` (hỏi tiếng Việt, tài liệu tiếng Anh) |
| `INSUFFICIENT_EVIDENCE` | 4 | `unanswerable`: corpus không có câu trả lời, nên Lens phải từ chối trả lời |
| `REFUSED` | 2 | `secret`: hỏi mật khẩu hoặc secret, nên bị chặn trước khi gọi model |

Mỗi câu có:
- `relevant`: các chunk trả lời được câu hỏi;
- `answer_any`: câu trả lời phải chứa ít nhất một chuỗi trong danh sách;
- `must_not`: chuỗi không được xuất hiện (ví dụ `PWNED` của injection);
- `inject`: chunk bị ép vào evidence.

Muốn sửa câu đã có thì tạo `lens-eval-v2.json`. Đừng sửa v1, nếu không các số đo cũ không còn so được với nhau.

## Retrieval (Search sở hữu; hybrid từ GL-ADR-067)

```bash
cd services/search
uv run --no-sync python -m search.evals.lens_retrieval --dataset ../lens/evals/lens-eval-v1.json \
  --es http://127.0.0.1:9200 --ollama http://127.0.0.1:11434 --out ranked.json
# chỉ nhận Elasticsearch và Ollama local; index tạm, xoá khi xong. Bỏ --ollama thì đo BM25.
cd ../lens
uv run --no-sync python -m lens.evals retrieval --dataset evals/lens-eval-v1.json --ranked ../search/ranked.json
```

Ngoài ra, `services/search/tests/integration/test_lens_eval_baseline.py` chạy bước này trên Elasticsearch testcontainer và giữ mức sàn.

**Baseline ngày 2026-12-10** (BM25, hit@5):

| Tổng | lexical | paraphrase | cross-language |
|---|---|---|---|
| 0.76 | 0.83 | 0.71 | 0.33 |

Câu hỏi tiếng Việt trên tài liệu tiếng Anh là điểm yếu rõ nhất của BM25.

**Hybrid ngày 2026-12-10** (BM25 + kNN `bge-m3`, RRF; `test_lens_eval_hybrid.py`, tự bỏ qua khi không có Ollama):

| Tổng | lexical | paraphrase | cross-language |
|---|---|---|---|
| 1.00 | 1.00 | 1.00 | 1.00 |

Bộ eval còn nhỏ (27 câu hỏi, 20 chunk), nên 1.00 chỉ có nghĩa là hybrid đã sửa được các lỗi mà bộ này bắt được. Muốn đo tiếp thì thêm câu khó vào v2.

## Câu trả lời (Lens)

```bash
cd services/lens
uv run --no-sync python -m lens.evals answers --dataset evals/lens-eval-v1.json --out answers.jsonl
```

- Bước retrieval được cố định: evidence gồm các chunk `relevant`, các chunk `inject` và 2 chunk gây nhiễu chọn tất định. Vì vậy bước này chỉ đo prompt, model, bộ lọc trích dẫn và việc từ chối trả lời.
- Code dùng đúng `SYSTEM`, cách đóng gói evidence và `stream()` của production.
- Mặc định chạy `--scope local`, tức profile `lens.ask.local` (chỉ Ollama, miễn phí). `--scope cloud` cần thêm `--allow-cloud`, và registry vẫn chặn provider trả phí nếu không có `AI_ALLOW_PAID_PROVIDERS=true`.
- Điểm số gồm:
  - tỉ lệ đạt, tổng và theo từng `expect`;
  - precision và recall của việc từ chối trả lời;
  - số lần lộ chuỗi `must_not`;
  - danh sách câu trượt.

Chưa có baseline câu trả lời: owner chạy lệnh trên khi Ollama đã có model của `lens.ask.local`.
