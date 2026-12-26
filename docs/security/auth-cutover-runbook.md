# Runbook: chuyển từ Cognito sang Identity tự cấp token (GL-ADR-065)

Người chạy: **owner**. Agent chỉ chuẩn bị code và lệnh. Không bước nào gọi AWS, trừ bước 5 (Terraform qua `tf-dev.ps1`) và bước 0 (tuỳ chọn, chỉ đọc).

## Trạng thái

| Phần | Trạng thái |
|---|---|
| Identity tự cấp JWT, refresh xoay vòng, đăng xuất, JWKS | **IMPLEMENTED** |
| Đăng nhập Google (code + PKCE, mã đăng nhập gắn trình duyệt) | **IMPLEMENTED**; chưa kiểm với tài khoản Google thật |
| Các service verify bằng `AUTH_ISSUER` / `AUTH_CLIENT_ID` / `JWKS_URL` | **IMPLEMENTED** |
| Web BFF (refresh, logout, Google) | **IMPLEMENTED**; E2E chưa chạy |
| Chuyển 49.501 tài khoản demo | **PLANNED**: owner chạy bước 3 |
| Gỡ Cognito trên AWS | **DONE** 2026-12-05: owner xoá pool trên console; module và biến Terraform đã gỡ |

## 0. (Tuỳ chọn) Xuất tài khoản thật

Cognito không cho xuất hash mật khẩu. Tài khoản thật được tạo lại **không có mật khẩu**: người dùng đặt lại bằng "Quên mật khẩu" (mã gửi về Mailpit ở môi trường dev) hoặc đăng nhập Google. Google tự liên kết theo email đã xác minh.

Lệnh dưới đây chỉ đọc, không tính MAU. Nó ghi ra file `real-users.jsonl` gồm `{email, sub}`, bỏ qua tài khoản demo:

```powershell
aws cognito-idp list-users --profile <aws-profile> --region ap-southeast-1 --user-pool-id <user-pool-id> --output json |
  python -c "import json,sys; [print(json.dumps({'email': a['Value'], 'sub': next(x['Value'] for x in u['Attributes'] if x['Name']=='sub')})) for u in json.load(sys.stdin)['Users'] for a in u['Attributes'] if a['Name']=='email' and not a['Value'].endswith('@demo.glitch.test')]" > E:\glitch-worldseed\owner\real-users.jsonl
```

Pool có hơn 60 user thì `list-users` trả nhiều trang. AWS CLI v2 tự gom các trang, trừ khi bạn đặt `--no-paginate`.

## 1. Chuẩn bị môi trường local

```powershell
cd deploy/docker; docker compose up -d postgres redis-live mailpit; cd ../..
pnpm services:env          # tạo khoá ký (%USERPROFILE%\.glitch\auth\signing.pem), ghi AUTH_*, SMTP, JWKS_URL cho mọi service
pnpm services:migrate      # identity 00011_local_auth, 00012_auth_code_binding
```

Kiểm: `services/identity/.env` có `AUTH_SIGNING_KEY_FILE` trỏ tới file nằm ngoài repo.

## 2. Chạy thử (không ghi gì)

```powershell
cd services/identity
go run ./cmd/migrate-accounts -env-file .env `
  -subs E:\glitch-worldseed\M\reports\demo-accounts-subs.jsonl `
  -demo E:\glitch-worldseed\M\reports\demo-accounts.json `
  -dry-run
```

Nếu có file từ bước 0, thêm `-real E:\glitch-worldseed\owner\real-users.jsonl`.

Kết quả mong đợi:
- `input: 49501 accounts`;
- `accounts created 49501`, `email conflicts 0`;
- `profiles repointed` bằng số profile demo đã nạp;
- `profiles still on Cognito 0` (khác 0 nghĩa là còn tài khoản thật chưa có trong `-real`).

Tool chỉ đọc `DATABASE_URL` và `AUTH_ISSUER` từ `-env-file`, không in gì. Nó từ chối mọi database không phải localhost.

## 3. Chạy thật

```powershell
$env:WORLDSEED_DEMO_PASSWORD = "<mật khẩu demo của WorldSeed>"
go run ./cmd/migrate-accounts -env-file .env -subs <như bước 2> -demo <như bước 2>   # thêm -real nếu có
Remove-Item Env:WORLDSEED_DEMO_PASSWORD
```

- Toàn bộ chạy trong **một transaction**.
- Chạy lại thì không thay đổi gì (`already there` = 49501).
- Hoàn tác trước khi xoá pool: thêm `-revert -cognito-issuer https://cognito-idp.ap-southeast-1.amazonaws.com/<user-pool-id>`.

## 4. Kiểm tra trên web

1. `pnpm services:run`, rồi chạy web.
2. Đăng nhập một tài khoản demo bằng mật khẩu demo.
3. Mở vài kênh và gửi tin.
4. Đăng ký tài khoản mới; lấy mã xác minh ở http://localhost:8025 (Mailpit).
5. Thử "Quên mật khẩu".
6. Chờ hơn 15 phút: phiên tự refresh, không bị đăng xuất.
7. Đăng xuất ở thiết bị khác.
8. Google: đặt `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` trong `services/identity/.env`. Ở Google Console, thêm redirect URI `http://localhost:8081/auth/oauth/google/callback`.

Kiểm SQL (chỉ đọc): `select oidc_issuer, count(*) from identity.user_profiles group by 1;` không còn dòng `https://cognito-idp...`.

## 5. Gỡ Cognito trên AWS — ĐÃ XONG 2026-12-05

Owner xoá pool trên console (tắt deletion protection, xoá domain, xoá pool). Sau đó agent gỡ `modules/cognito` và các biến/output Cognito trong `live/dev`. Việc còn lại là dọn state một lần (chỉ ghi state local, không đổi gì trên AWS, $0):

```powershell
cd infra/terraform/live/dev
$tf = "..\..\scripts\tf-dev.ps1"; $p = "<aws-profile>"; $acct = "<account-id>"
& $tf -Profile $p -ExpectedAccountId $acct init
& $tf -Profile $p -ExpectedAccountId $acct plan "-out=cleanup.tfplan"   # 0 to add, 0 to change, 0 to destroy
& $tf -Profile $p -ExpectedAccountId $acct apply cleanup.tfplan
Remove-Item cleanup.tfplan
```

Đối số `-out=...` phải đặt trong ngoặc kép: PowerShell tách `-out=cleanup.tfplan` thành hai đối số khi truyền qua script.

Cách làm cũ bằng Terraform (để tham khảo):

Pool đang có `deletion_protection=ACTIVE`, nên phải làm hai lần apply:

Chạy từ `infra/terraform/live/dev`. `tf-dev.ps1` bắt buộc có `-Profile` và `-ExpectedAccountId` (12 số), và `apply` chỉ nhận file plan đã lưu (`*.tfplan` đã nằm trong `.gitignore`):

```powershell
cd infra/terraform/live/dev
$tf = "..\..\scripts\tf-dev.ps1"; $p = "<aws-profile>"; $acct = "<account-id>"
& $tf -Profile $p -ExpectedAccountId $acct init
```

1. Trong `terraform.tfvars`, đặt `cognito_deletion_protection = false`, rồi chạy:
   ```powershell
   & $tf -Profile $p -ExpectedAccountId $acct plan "-out=cognito-1.tfplan"
   & $tf -Profile $p -ExpectedAccountId $acct apply cognito-1.tfplan   # gõ account ID để xác nhận
   ```
   Plan đúng chỉ có **1 thay đổi tại chỗ**: `deletion_protection` chuyển sang `INACTIVE`.
2. Đặt `enable_cognito = false`, rồi chạy lại với file `cognito-2.tfplan`. Xong thì xoá hai file `.tfplan`.
   - Plan đúng **xoá 4 resource**: pool, client, domain và Google IdP (nếu có).
   - Xoá pool không phát sinh MAU.
3. Báo cho agent. Agent sẽ xoá `modules/cognito`, phần Cognito trong `live/dev` và các kiểm tra Cognito trong CI.

Sau bước 5 không còn hoàn tác được: `-revert` mất ý nghĩa.
