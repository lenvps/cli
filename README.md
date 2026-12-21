# lenvps

Dòng lệnh của [LenVPS](https://app.lenvps.com): tạo project, đặt biến, deploy, quản lý domain từ terminal hay từ CI. CLI chỉ gọi API công khai `/api/v1` của LenVPS, không chứa bí mật nào, và không gửi số liệu sử dụng.

## Cài đặt

**Tải bản build sẵn** từ [GitHub Releases](https://github.com/lenvps/cli/releases): chọn file `lenvps-<hệ điều hành>-<kiến trúc>`, đổi tên thành `lenvps` (Windows: `lenvps.exe`), đặt vào thư mục có trong `PATH`.

```sh
# macOS Apple Silicon, ví dụ
curl -fLo lenvps https://github.com/lenvps/cli/releases/latest/download/lenvps-darwin-arm64
chmod +x lenvps && sudo mv lenvps /usr/local/bin/
lenvps version
```

**Build từ mã nguồn** (cần Go 1.26.3 trở lên):

```sh
make build          # ra dist/lenvps
make release        # build cho macOS, Linux, Windows (amd64, arm64) vào dist/
```

Homebrew và Scoop: sắp có.

**Nâng cấp**: `lenvps upgrade` tải bản mới, kiểm chữ ký Ed25519 của danh sách phát hành và SHA-256 của file, rồi mới thay file đang chạy. Cài bằng Homebrew hay Scoop thì nâng cấp bằng trình đó.

## Đăng nhập

```sh
lenvps login
```

CLI in một mã (ví dụ `WDJB-MJHT`) và link tới trang `/cli`, rồi mở trình duyệt nếu được. Trên trang đó bạn đăng nhập Google, kiểm mã trùng với mã trên terminal rồi bấm **Cho phép**. Máy không có trình duyệt (máy chủ qua SSH): chạy `lenvps login --no-browser` và mở link trên máy khác.

- Token lưu trong kho khoá của hệ điều hành: Keychain (macOS), Credential Manager (Windows), Secret Service (Linux).
- Máy không có kho khoá: token lưu ở `~/.config/lenvps/credentials`, quyền `0600`. Nếu file này bị đổi sang quyền rộng hơn (ví dụ `0644`), CLI từ chối đọc và yêu cầu `chmod 600`.
- Đặt `LENVPS_NO_KEYRING=1` để luôn dùng file (máy chủ không có giao diện).
- Token có hạn; xem và thu hồi ở trang **Tài khoản › Dòng lệnh** trên web.
- `lenvps login` lần nữa trên cùng máy: lưu token mới xong, CLI thu hồi token cũ của máy này. Token cũ đã hết hạn thì bỏ qua; mất mạng thì chỉ cảnh báo, đăng nhập mới vẫn xong.
- `lenvps logout` thu hồi token trên máy chủ rồi xoá token trên máy. Mất mạng hay máy chủ từ chối token thì token vẫn bị xoá trên máy, nhưng lệnh báo lỗi "CHƯA thu hồi được token trên máy chủ" và thoát mã 1, để script chạy `set -e` biết token có thể vẫn còn dùng được. Chưa đăng nhập thì `logout` thoát mã 0.
- `lenvps whoami` xem tài khoản, workspace và hạn token. Với token project (`LENVPS_TOKEN=lvp_…`), lệnh chỉ báo đây là token project, không gắn với người dùng.
- `lenvps open` mở trang project trên web; thêm `--service <slug>` để mở trang service.

CLI không bao giờ in token ra màn hình hay log.

## Bắt đầu

```sh
lenvps init "Cửa hàng An"                         # tạo project, gắn thư mục hiện tại
lenvps add --repo shop/api --root-dir /api --port 3000
lenvps variables set DATABASE_URL                 # gõ giá trị, chữ không hiện
lenvps deploy --wait
lenvps status
lenvps domain add shop.vn                         # in bản ghi CNAME và TXT cần tạo
```

Đã có project: `lenvps link` (hỏi chọn) hoặc `lenvps link --project shop --environment production --service api`. Thông tin gắn nằm trong `.lenvps/project.json`, chỉ gồm ID, không có bí mật; CLI tự thêm `.lenvps/` vào `.gitignore` nếu thư mục có `.gitignore`.

### Biến

```sh
lenvps variables                       # chỉ in tên biến
lenvps variables set API_KEY           # đọc giá trị từ stdin, không vào lịch sử shell
printf %s "$API_KEY" | lenvps variables set API_KEY
lenvps variables set NODE_ENV=production   # chỉ cho giá trị KHÔNG bí mật (CLI sẽ cảnh báo)
lenvps variables import .env
lenvps variables --values              # in cả giá trị: cần quyền admin, được ghi kiểm toán
```

## Dùng trong CI

Tạo **token project** trên web (Project › Token, mỗi token gắn với một project và một môi trường, mặc định không đọc được giá trị biến) rồi lưu vào secret của CI với tên `LENVPS_TOKEN`. Khi có `LENVPS_TOKEN`, CLI dùng nó thay cho token đăng nhập.

Trong CI không có file `.lenvps/project.json` (nó nằm trong `.gitignore`), nên truyền ID bằng biến hay cờ. Nên dùng ID thay cho slug: tìm theo slug cần đọc danh sách project của workspace, việc mà token project có thể không được phép.

```yaml
# GitHub Actions
- name: Deploy
  env:
    LENVPS_TOKEN: ${{ secrets.LENVPS_TOKEN }}
    LENVPS_PROJECT: 2f0c…            # ID project
    LENVPS_ENVIRONMENT: 9a1e…        # ID môi trường
    LENVPS_SERVICE: 5b7d…            # ID service
  run: |
    curl -fLo lenvps https://github.com/lenvps/cli/releases/latest/download/lenvps-linux-amd64
    chmod +x lenvps
    ./lenvps deploy --commit "$GITHUB_SHA" --wait --json
```

`deploy --wait` in log build ra stderr trong lúc chờ, và thoát mã khác 0 nếu bản deploy hỏng, nên bước CI sẽ đỏ.

## Lệnh

| Nhóm | Lệnh |
| --- | --- |
| Tài khoản | `login`, `logout`, `whoami`, `workspace list`, `workspace use` |
| Project | `init`, `link`, `unlink`, `list`, `status`, `open`, `environment list\|use\|new\|delete` |
| Service | `add --repo\|--image`, `service list\|use\|info\|set\|delete` |
| Biến | `variables`, `variables --values`, `variables set\|delete\|import` |
| Deploy | `deploy [--commit] [--wait]`, `redeploy`, `rollback [ID]`, `cancel [ID]`, `deployments` |
| Log | `logs [--build\|--deploy\|--http] [-f] [--since] [--filter] [--status] [--deployment]` |
| Mạng | `domain list\|add\|remove\|verify`, `tcp enable\|disable` |
| Tiện ích | `doctor`, `upgrade`, `completion bash\|zsh\|fish\|powershell`, `version` |

Chưa hỗ trợ vì API chưa có (gọi sẽ báo rõ và thoát mã 1): `metrics`, `run`, `connect`, `ssh`, `db`, `up`, `usage`, `invoices`, `template`, `add --template`.

Mọi lệnh có `--json` (kết quả ra stdout; lỗi ra stderr dạng `{"error", "code", "status"}`). Lệnh xoá hay mở cổng hỏi xác nhận; chạy không tương tác thì thêm `--yes`. Xem chi tiết: `lenvps <lệnh> --help`.

## Biến môi trường

| Biến | Ý nghĩa |
| --- | --- |
| `LENVPS_TOKEN` | Token project cho CI (`lvp_…`). Ưu tiên hơn token đăng nhập |
| `LENVPS_API_URL` | Địa chỉ API, mặc định `https://app.lenvps.com`. Chỉ nhận `https://`, trừ `http://localhost` và `http://127.0.0.1` (máy dev, ví dụ `http://localhost:3200`) |
| `LENVPS_WORKSPACE`, `LENVPS_PROJECT`, `LENVPS_ENVIRONMENT`, `LENVPS_SERVICE` | Chọn đối tượng (ID hoặc slug), thay cho file link |
| `LENVPS_CONFIG_DIR` | Thư mục cấu hình, mặc định `~/.config/lenvps` |
| `LENVPS_NO_KEYRING=1` | Không dùng kho khoá, lưu token vào file `0600` |
| `LENVPS_RELEASE_URL` | Nơi tải bản phát hành cho `upgrade` (mặc định GitHub Releases) |

Thứ tự chọn đối tượng: cờ (`--project`…), rồi biến `LENVPS_*`, rồi `.lenvps/project.json` của thư mục hiện tại hay thư mục cha gần nhất.

## Mã thoát

| Mã | Khi nào |
| --- | --- |
| 0 | Xong |
| 1 | Lỗi (API, mạng, deploy hỏng, lệnh chưa hỗ trợ, `logout` chưa thu hồi được token trên máy chủ) |
| 2 | Gõ sai lệnh, cờ hay đối số |
| 130 | Bị ngắt bằng Ctrl-C (trừ `logs -f`: Ctrl-C là cách dừng theo dõi, thoát mã 0) |

## Bảo mật

- Token chỉ gửi tới địa chỉ API đã chọn, qua `https://` (TLS 1.2 trở lên, bộ mã AEAD). CLI không theo chuyển hướng sang host khác.
- Token lưu riêng theo từng địa chỉ API: đổi `--api-url` không gửi token của máy chủ này sang máy chủ khác.
- Mọi chữ đến từ máy chủ (tên, commit, thông báo lỗi, log) được lọc bỏ mã điều khiển terminal trước khi in: không xoá màn hình, đổi tiêu đề, ghi clipboard (OSC 52), giả link (OSC 8) hay ghi đè dòng bằng `\r` được. Với `--json`, ký tự điều khiển được escape.
- Bản phát hành build bằng module mật mã FIPS 140-3 của Go (`GOFIPS140=v1.0.0`) và chạy ở chế độ `fips140=on`.

Báo lỗ hổng bảo mật: gửi riêng cho nhóm LenVPS, không mở issue công khai.

## Phát hành

```sh
make release VERSION=0.2.0 RELEASE_PUBKEYS=<khoá công khai Ed25519, base64>
make manifest VERSION=0.2.0 SIGN_KEY=/đường/dẫn/khoá-bí-mật.pem   # chỉ chạy trong CI phát hành
```

`dist/` khi đó có các file `lenvps-<os>-<arch>`, `manifest.json` (phiên bản, kích thước, SHA-256 từng file) và `manifest.json.sig` (chữ ký Ed25519, base64). Tải cả ba loại lên GitHub Release. Bản build không có `RELEASE_PUBKEYS` thì `lenvps upgrade` báo không tự nâng cấp được.

## Phát triển

```sh
make check          # gofmt, go vet, go test
```

Mã chia theo tính năng: `internal/commands/<nhóm lệnh>`, client API ở `internal/api`, lọc terminal ở `internal/termsafe`, token ở `internal/credentials`. Test giả lập API bằng `httptest`, không cần máy chủ thật.

## Giấy phép

Phát hành theo [Apache License 2.0](LICENSE). Xem thêm [NOTICE](NOTICE).
