# Object storage trên AWS S3 thật (dev)

Trạng thái: **IMPLEMENTED** từ 2026-12-04.
- Ba bucket và CloudFront đã được apply trong account dev.
- LocalStack không còn chạy S3 (`SERVICES: sqs,sns`). Mọi thao tác S3 đều đi tới S3 thật.

## Vì sao chuyển

Máy dev không còn đủ dung lượng cho S3 của LocalStack. Hơn nữa, bản community của LocalStack không giữ object qua các lần restart.

Postgres, Redis, SNS và SQS vẫn chạy local.

## Ba bucket (module `infra/terraform/modules/object-storage`)

| Bucket | Chứa | Truy cập | Lifecycle |
|---|---|---|---|
| `glitch-dev-ingest` | Video gốc của Glint, chưa qua kiểm | Presigned PUT từ trình duyệt; transcoder đọc | Xoá sau 7 ngày; multipart dở dang xoá sau 1 ngày |
| `glitch-dev-private` | File đính kèm tin nhắn, cả trong DM | Presigned GET ngắn hạn, chỉ cấp sau khi Messaging kiểm quyền | Có versioning; bản cũ giữ 30 ngày |
| `glitch-dev-public` | Sticker, avatar, banner, asset community, cosmetics, rendition và poster của Glint | CloudFront (OAC); một số service vẫn ký presigned GET | Multipart dở dang xoá sau 7 ngày |

Cả ba bucket đều:
- bật Block Public Access;
- đặt `BucketOwnerEnforced`;
- mã hoá SSE-S3, bật bucket key;
- có policy chặn mọi truy cập không qua TLS;
- giới hạn CORS ở `http://localhost:3000` và `http://127.0.0.1:3000`.

Bucket public không bao giờ cho đọc trực tiếp. Chỉ distribution CloudFront của chính nó mới được đọc object, qua điều kiện `AWS:SourceArn`.

### Sticker

- `GET /api/stickers/file/{id}` (BFF) gọi Messaging. Messaging kiểm tra người dùng và trạng thái ACTIVE của sticker, rồi trả **308** tới `STICKER_PUBLIC_BASE_URL/stickers/<sha>.webp`.
- Trình duyệt lấy byte thẳng từ edge CloudFront. Key là hash nội dung nên object cache được một năm.
- Byte sticker không còn đi qua BFF hay Messaging.
- Khi chưa đặt `STICKER_PUBLIC_BASE_URL`, Messaging stream byte như trước. Chế độ này chỉ dành cho test.

## Code

- **`libs/go/platform/s3conn`** dựng client S3 theo `S3_MODE`:
  - `aws`: credentials **chỉ** lấy từ AWS profile `S3_AWS_PROFILE`; static key bị từ chối; service báo lỗi ngay lúc khởi động nếu profile không cho credentials.
  - `localstack`: chỉ còn dùng cho test với container LocalStack riêng.
- Năm service dùng helper này: identity, community, messaging (api và asset-scanner), cosmetics, publishing (api và transcoder).
- `pnpm services:env -Storage aws -AwsProfile <profile> -PublicCdnUrl https://<cdn>` ghi `S3_*` và `STICKER_PUBLIC_BASE_URL`. Lệnh không ghi key nào.

## Các bước owner (agent không chạy lệnh AWS ghi dữ liệu)

1. **Terraform:** `enable_object_storage = true`, rồi plan và apply qua `infra/terraform/scripts/tf-dev.ps1`. State nằm ở `%USERPROFILE%\.glitch\tfstate\dev`.
2. **Chuyển sticker từ private sang public**, rồi xoá bản ở private (bucket private có versioning, nên bản xoá vẫn khôi phục được trong 30 ngày):

   ```powershell
   aws s3 sync s3://glitch-dev-private/stickers/ s3://glitch-dev-public/stickers/ --profile observa
   aws s3 rm s3://glitch-dev-private/stickers/ --recursive --profile observa
   ```

3. **Ghi env và restart:**

   ```powershell
   powershell -NoProfile -ExecutionPolicy Bypass -File tools\dev-env-init.ps1 -Storage aws -AwsProfile observa -PublicCdnUrl https://<public_cdn_domain>
   pnpm services:stop; pnpm services:run
   ```

4. **Bỏ S3 khỏi LocalStack:** container phải được tạo lại thì `SERVICES` mới có hiệu lực (`docker compose up -d localstack`). SNS và SQS được bootstrap tạo lại; message đang nằm trong queue và DLQ sẽ mất.

## Dữ liệu cũ

Các object chỉ có trong S3 của LocalStack đã mất từ trước, vì LocalStack không giữ object qua restart và snapshot đang rỗng. DB vẫn trỏ tới chúng:

| Loại | Số dòng |
|---|---|
| Asset cosmetics | 254 |
| Animation cosmetics | 5 |
| Rendition Glint | 36 |
| Poster Glint | 6 |
| File đính kèm từ seed (metadata, không có byte) | 928 |

Cách nạp lại:
- **Cosmetics:** import lại bằng Designer Studio.
- **Glint:** upload lại.

## Còn lại (PLANNED)

- **Avatar, asset community, cosmetics, Glint:** trả URL CloudFront thay cho presigned GET, giống sticker.
- **Ingest cho mọi upload:** upload của Messaging, Identity và Community cũng vào bucket ingest; chỉ chép sang bucket đích sau khi được chấm CLEAN.
- **IAM riêng cho service:** thay profile cá nhân bằng role có quyền tối thiểu theo prefix.
