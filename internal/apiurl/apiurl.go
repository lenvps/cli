// Package apiurl chọn và kiểm địa chỉ API mà CLI gửi token tới.
package apiurl

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Default là địa chỉ của LenVPS.
const Default = "https://app.lenvps.com"

// EnvVar đổi địa chỉ API (ví dụ máy dev http://localhost:3200).
const EnvVar = "LENVPS_API_URL"

// loopbackHosts: chỉ các host này được dùng http://, vì token không rời khỏi máy.
var loopbackHosts = map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}

// Resolve chọn theo thứ tự: cờ --api-url, biến LENVPS_API_URL, mặc định.
func Resolve(flag, env string) (*url.URL, error) {
	for _, v := range []string{flag, env} {
		if strings.TrimSpace(v) != "" {
			return Parse(v)
		}
	}
	return Parse(Default)
}

// Parse kiểm và chuẩn hoá địa chỉ về dạng scheme://host[:port].
// Chỉ nhận https://, trừ http://localhost và http://127.0.0.1 cho máy dev: token gửi qua http
// tới host khác thì ai ở giữa đường cũng đọc được.
func Parse(raw string) (*url.URL, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.Host == "" {
		return nil, errors.New("địa chỉ API không hợp lệ, ví dụ đúng: https://app.lenvps.com")
	}
	if u.User != nil {
		return nil, errors.New("địa chỉ API không được chứa tên đăng nhập hay mật khẩu")
	}
	if u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("địa chỉ API chỉ gồm scheme và host, không có đường dẫn hay tham số")
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	switch {
	case scheme == "https":
	case scheme == "http" && loopbackHosts[host]:
	case scheme == "http":
		return nil, fmt.Errorf("chỉ nhận https:// (http:// chỉ cho localhost và 127.0.0.1); địa chỉ đang dùng: %s", u.Redacted())
	default:
		return nil, errors.New("địa chỉ API phải bắt đầu bằng https://")
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
			return nil, errors.New("cổng trong địa chỉ API không hợp lệ")
		}
	}
	return &url.URL{Scheme: scheme, Host: strings.ToLower(u.Host)}, nil
}

// Origin trả "scheme://host[:port]", dùng làm khoá lưu token theo từng máy chủ.
func Origin(u *url.URL) string { return u.Scheme + "://" + u.Host }

// SameOrigin so scheme và host (kèm cổng).
func SameOrigin(a, b *url.URL) bool {
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
}

// SafeLink kiểm một link do máy chủ trả (trang đăng nhập, trang xác nhận) trước khi in hay mở:
// phải cùng origin với API. Link tương đối được ghép với base.
func SafeLink(base *url.URL, link string) (*url.URL, error) {
	ref, err := url.Parse(strings.TrimSpace(link))
	if err != nil || ref.User != nil {
		return nil, errors.New("link máy chủ trả về không hợp lệ")
	}
	u := base.ResolveReference(ref)
	if !SameOrigin(u, base) {
		return nil, fmt.Errorf("link máy chủ trả về trỏ sang host khác (%s): không mở", u.Host)
	}
	return u, nil
}
