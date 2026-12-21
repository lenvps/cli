# Nhật ký thay đổi

Ghi theo [Keep a Changelog](https://keepachangelog.com/vi/1.1.0/), phiên bản theo [SemVer](https://semver.org/lang/vi/).

## [Chưa phát hành]

## [0.2.2] - 2026-12-21

### Sửa

- Địa chỉ API mặc định là `https://app.lenvps.com`. Bản cũ gọi `app.lenvps.vn`, địa chỉ chưa hoạt động, nên `lenvps login` lỗi nếu không đặt `LENVPS_API_URL`.

## [0.2.1] - 2026-12-21

### Sửa

- Bỏ lời nhắc "đăng nhập Google lại" ở `service delete`, `tcp enable`, `variables --values`: token dòng lệnh không bị hỏi lại, và LenVPS đã thay bước đó bằng mã 2 lớp trên web. Lỗi dạng JSON không còn trường `reauth_url`.

## [0.2.0] - 2026-12-15

### Thêm

- File build sẵn cho macOS, Linux, Windows (amd64, arm64) trên GitHub Releases, kèm `manifest.json` ký Ed25519: `lenvps upgrade` tự nâng cấp được.
- `logs`: log chạy (mặc định, hoặc `--deploy`), log build (`--build`), log mạng (`--http`); `-f` theo dõi bằng long-poll, `--since`, `--filter`, `--status`, `--deployment`, `--json` in NDJSON. Bị 429, 503 khi theo dõi, hay khi đọc một lần mà đã lấy xong trang đầu, thì chờ theo `Retry-After` rồi đọc tiếp.
- `deploy --wait` in log build ra stderr trong lúc chờ.

## [0.1.1] - 2026-12-12

### Thêm

- Giấy phép Apache-2.0: file `LICENSE`, `NOTICE`, mục "Giấy phép" trong README.

## [0.1.0] - 2026-12-12

Bản thử đầu tiên. Mới test với API giả (`httptest`), chưa chạy với máy chủ LenVPS thật.

### Thêm

- Tài khoản: `login` (đăng nhập qua trình duyệt, có `--no-browser`), `logout`, `whoami`, `workspace list|use`.
- Project: `init`, `link`, `unlink`, `list`, `status`, `open`, `environment list|use|new|delete`.
- Service: `add --repo|--image`, `service list|use|info|set|delete`.
- Biến: `variables`, `variables --values`, `variables set|delete|import`; giá trị bí mật đọc từ stdin.
- Deploy: `deploy [--commit] [--wait]`, `redeploy`, `rollback`, `cancel`, `deployments`.
- Mạng: `domain list|add|remove|verify`, `tcp enable|disable`.
- Tiện ích: `doctor`, `upgrade` (kiểm chữ ký Ed25519 và SHA-256), `completion`, `version`.
- Mọi lệnh có `--json`. Token lưu trong kho khoá của hệ điều hành, hoặc file quyền `0600`.
- Lọc mã điều khiển terminal trong mọi chữ đến từ máy chủ.

### Chưa có

- `logs`, `metrics`, `run`, `connect`, `ssh`, `db`, `up`, `usage`, `invoices`, `template`, `add --template`: chờ API.
- Chưa có file build sẵn và chưa ký phát hành (chưa có khoá ký).

[Chưa phát hành]: https://github.com/lenvps/cli/compare/v0.2.2...HEAD
[0.2.2]: https://github.com/lenvps/cli/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/lenvps/cli/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/lenvps/cli/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/lenvps/cli/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/lenvps/cli/releases/tag/v0.1.0
