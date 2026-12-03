# Object storage trên AWS S3 thật (dev)

Trạng thái: **PARTIAL**
- Code và Terraform đã xong.
- Bucket chỉ tồn tại sau khi owner chạy `apply`.
- Asset public vẫn được phục vụ bằng presigned GET, chưa phục vụ qua CloudFront.

## Vì sao chuyển

Máy dev không còn đủ dung lượng cho S3 của LocalStack. Hơn nữa, bản community của LocalStack không giữ object qua các lần restart.

Postgres, Redis, SNS và SQS vẫn chạy local. Chỉ object storage chuyển sang S3 thật.

## Ba bucket (module `infra/terraform/modules/object-storage`)

| Bucket | Chứa | Truy cập | Lifecycle |
|---|---|---|---|
| `glitch-dev-ingest` | Video gốc của Glint, chưa qua kiểm | Presigned PUT từ trình duyệt; transcoder đọc | Xoá sau 7 ngày; multipart dở dang xoá sau 1 ngày |
| `glitch-dev-private` | File đính kèm tin nhắn (cả DM), sticker | Presigned GET ngắn hạn, chỉ cấp sau khi Messaging kiểm quyền | Có versioning; bản cũ giữ 30 ngày |
| `glitch-dev-public` | Avatar, banner, asset community, cosmetics, rendition và poster của Glint | Hiện tại: presigned GET. Sau này: CloudFront (OAC) | Multipart dở dang xoá sau 7 ngày |

Cả ba bucket đều:
- bật Block Public Access;
- đặt `BucketOwnerEnforced`;
- mã hoá SSE-S3, bật bucket key;
- có policy chặn mọi truy cập không qua TLS;
- giới hạn CORS ở `http://localhost:3000` và `http://127.0.0.1:3000`.

Bucket public không bao giờ cho đọc trực tiếp. Chỉ distribution CloudFront của chính nó mới được đọc object, qua điều kiện `AWS:SourceArn`.

## Code (IMPLEMENTED)

- **`libs/go/platform/s3conn`** dựng client S3 theo hai chế độ, chọn bằng `S3_MODE`:
  - `localstack` (mặc định): chỉ chấp nhận host LocalStack, từ chối `*.amazonaws.com`;
  - `aws`: credentials lấy **chỉ** từ AWS profile `S3_AWS_PROFILE`. Nếu `.env` có static key thì service từ chối khởi động; nếu profile không cho credentials thì service báo lỗi ngay lúc khởi động.
- Năm service dùng helper này: identity, community, messaging (api và asset-scanner), cosmetics, publishing (api và transcoder).
- `pnpm services:env -Storage aws -AwsProfile <profile>` ghi `S3_*` cho cả năm service theo bảng trên. Lệnh không ghi key nào. Lần chạy sau không có `-Storage` thì giữ chế độ đang dùng.

## Các bước owner chạy (agent không được chạy)

1. **Bật module**
   - Thêm `enable_object_storage = true` vào file tfvars của `infra/terraform/live/dev`. Tên bucket mặc định là `glitch-dev-*`.
   - Tên bucket S3 là duy nhất trên toàn cầu. Nếu tên đã có người dùng, đặt `*_bucket_name` khác và truyền `-S3BucketPrefix` tương ứng ở bước 3.
2. **Plan, rồi apply** qua `scripts/tf-dev.ps1`:
   - Plan cần cho thấy 3 bucket, các cấu hình đi kèm, 1 OAC và 1 distribution.
   - Plan **không** được động tới Cognito.
   - CloudFront mất khoảng 5–10 phút để deploy.
3. **Ghi `.env` cho các service:** `pnpm services:env -Storage aws -AwsProfile <profile>`.
   - Profile cần các quyền `s3:GetObject`, `PutObject`, `DeleteObject`, `ListBucket` trên ba bucket.
   - Restart: `pnpm services:stop`, rồi `pnpm services:run`. Log cần có dòng `s3: attachments enabled (mode=aws ...)`.
4. **Nạp lại sticker** từ catalog trên đĩa (đây là dữ liệu duy nhất cần nạp lại; snapshot `~/.glitch/s3-backup` đang rỗng):

   ```powershell
   aws s3 sync E:\glitch-worldseed\stickers\assets s3://glitch-dev-private/stickers/ --content-type image/webp --cache-control "private, max-age=31536000, immutable" --profile <profile>
   aws s3 sync E:\glitch-worldseed\stickers\thumbs s3://glitch-dev-private/stickers/thumbs/ --content-type image/webp --cache-control "private, max-age=31536000, immutable" --profile <profile>
   ```

5. **Kiểm** từng luồng:
   - đổi avatar;
   - upload icon cho community;
   - gửi một file đính kèm trong kênh và trong DM;
   - mở picker sticker;
   - upload asset trong Designer Studio;
   - upload một Glint.

## Chi phí (ap-southeast-1, cần kiểm lại theo bảng giá AWS)

- **Lưu trữ:** khoảng $0.025/GB/tháng; 8k sticker WebP chỉ khoảng vài trăm MB.
- **Request:** PUT khoảng $0.005/1k, GET khoảng $0.0004/1k.
- **CloudFront:** free tier 1 TB egress mỗi tháng.

## Còn lại (PLANNED)

- **Phục vụ asset public qua CloudFront:**
  - thêm `ASSET_PUBLIC_BASE_URL`, trả URL CloudFront thay cho presigned GET;
  - dùng `Cache-Control: immutable`.
- **Ingest cho mọi upload:** upload của Messaging, Identity và Community cũng vào bucket ingest; chỉ chép sang bucket đích sau khi scanner chấm CLEAN. Hiện tại các upload này vẫn ghi thẳng vào bucket đích.
- **IAM riêng cho service:** thay profile cá nhân bằng user hoặc role có quyền tối thiểu theo prefix.
