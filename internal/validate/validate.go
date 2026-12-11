// Package validate kiểm input ngay trên máy khách để báo lỗi sớm, trước khi gọi API.
// Luật chép từ libs/validate của repo chính (CLI không được import repo chính); máy chủ vẫn
// là nơi kiểm cuối cùng.
package validate

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxEnvValue: giá trị một biến tối đa 32 KB.
const MaxEnvValue = 32 << 10

// MaxDotenv: một lần import biến tối đa 256 KB (docs/WEB-CLIENT.md mục 4.1).
const MaxDotenv = 256 << 10

var (
	uuidRe       = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	slugRe       = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,30}$`)
	envSlugRe    = regexp.MustCompile(`^[a-z][a-z0-9]{1,14}$`)
	envKeyRe     = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)
	repoRe       = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}$`)
	imageRefRe   = regexp.MustCompile(`^([a-z0-9.-]+(:[0-9]{1,5})?/)?[a-z0-9]([a-z0-9._/-]*[a-z0-9])?(:[A-Za-z0-9_.-]{1,128})?@sha256:[0-9a-f]{64}$`)
	commitRe     = regexp.MustCompile(`^[0-9a-f]{40}$`)
	healthPathRe = regexp.MustCompile(`^/[A-Za-z0-9._~/%-]{0,200}$`)
	labelRe      = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	tldRe        = regexp.MustCompile(`^([a-z]{2,63}|xn--[a-z0-9-]{1,59})$`)
)

// UUID: ID của mọi tài nguyên là UUID chữ thường.
func UUID(s string) bool { return uuidRe.MatchString(s) }

// Slug kiểm slug của project, service.
func Slug(s string) error {
	if !slugRe.MatchString(s) {
		return errors.New("slug chỉ gồm chữ thường a-z, số, dấu gạch ngang; 2 tới 31 ký tự; bắt đầu bằng chữ hoặc số")
	}
	if strings.HasSuffix(s, "-") || strings.Contains(s, "--") {
		return errors.New("slug không kết thúc bằng dấu gạch, không có hai dấu gạch liền nhau")
	}
	if strings.HasPrefix(s, "lenvps") {
		return errors.New("slug bắt đầu bằng lenvps dành cho hệ thống")
	}
	return nil
}

// EnvSlug kiểm slug môi trường.
func EnvSlug(s string) error {
	if !envSlugRe.MatchString(s) {
		return errors.New("slug môi trường chỉ gồm chữ thường và số, 2 tới 15 ký tự, bắt đầu bằng chữ")
	}
	return nil
}

// EnvKey kiểm tên biến. Tiền tố LENVPS_ dành cho hệ thống.
func EnvKey(s string) error {
	if len(s) > 128 || !envKeyRe.MatchString(s) {
		return errors.New("tên biến chỉ gồm A-Z, 0-9, dấu gạch dưới, không bắt đầu bằng số, tối đa 128 ký tự")
	}
	if strings.HasPrefix(s, "LENVPS_") {
		return errors.New("tên biến bắt đầu bằng LENVPS_ dành cho hệ thống")
	}
	return nil
}

// EnvValue kiểm giá trị biến: UTF-8, không NUL, tối đa 32 KB.
func EnvValue(s string) error {
	if len(s) > MaxEnvValue {
		return errors.New("giá trị biến dài quá 32 KB")
	}
	if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return errors.New("giá trị biến phải là UTF-8 và không chứa ký tự NUL")
	}
	return nil
}

// SingleLine kiểm chuỗi một dòng: không ký tự điều khiển hay ký tự ẩn (bidi, zero-width).
func SingleLine(s string, max int) error {
	if len(s) > max {
		return fmt.Errorf("dài quá %d ký tự", max)
	}
	if !utf8.ValidString(s) {
		return errors.New("không phải UTF-8 hợp lệ")
	}
	for _, r := range s {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return errors.New("chỉ được một dòng, không có ký tự điều khiển hay ký tự ẩn")
		}
	}
	return nil
}

// DisplayName kiểm tên hiển thị (workspace, project, service): 1–64 ký tự, một dòng.
func DisplayName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("tên không được để trống")
	}
	if utf8.RuneCountInString(s) > 64 {
		return "", errors.New("tên dài quá 64 ký tự")
	}
	if err := SingleLine(s, 256); err != nil {
		return "", fmt.Errorf("tên %w", err)
	}
	return s, nil
}

// Repo kiểm "owner/name" của GitHub.
func Repo(s string) error {
	if !repoRe.MatchString(s) || strings.Contains(s, "..") {
		return errors.New("repo phải có dạng owner/name")
	}
	return nil
}

// ImageRef: image phải ghim digest để bản deploy không đổi theo tag trôi.
func ImageRef(s string) error {
	if !strings.Contains(s, "@sha256:") {
		return errors.New("image phải ghim digest (…@sha256:…), không nhận tag trôi")
	}
	if len(s) > 512 || !imageRefRe.MatchString(s) {
		return errors.New("image không đúng định dạng")
	}
	return nil
}

// Branch kiểm tên nhánh git (không bắt đầu bằng "-" để không thành đối số của git).
func Branch(b string) error {
	bad := b == "" || len(b) > 200 || strings.HasPrefix(b, "-") || strings.HasPrefix(b, "/") ||
		strings.HasSuffix(b, "/") || strings.HasSuffix(b, ".lock") || strings.HasSuffix(b, ".") ||
		strings.Contains(b, "..") || strings.Contains(b, "//") || strings.Contains(b, "@{") || b == "@"
	for _, r := range b {
		if r < 0x21 || r == 0x7f || strings.ContainsRune("~^:?*[\\", r) {
			bad = true
		}
	}
	if bad {
		return errors.New("tên nhánh không hợp lệ")
	}
	return nil
}

// Commit kiểm mã commit đầy đủ 40 ký tự hex.
func Commit(s string) error {
	if !commitRe.MatchString(s) {
		return errors.New("commit phải là mã SHA đầy đủ 40 ký tự hex (git rev-parse HEAD)")
	}
	return nil
}

// Port kiểm cổng của container.
func Port(n int) error {
	if n < 1 || n > 65535 {
		return errors.New("cổng phải từ 1 tới 65535")
	}
	return nil
}

// HealthPath kiểm đường kiểm tra sức khoẻ; không có "//" để không đổi được host.
func HealthPath(s string) error {
	if !healthPathRe.MatchString(s) || strings.Contains(s, "//") {
		return errors.New("đường kiểm tra sức khoẻ phải bắt đầu bằng / và chỉ gồm chữ, số, . _ ~ % - /")
	}
	return nil
}

// platformZones: domain của LenVPS, khách không thêm được.
var platformZones = []string{"lenvps.app", "lenvps.vn"}

// Hostname kiểm domain riêng. Domain có chữ không phải ASCII để máy chủ chuyển sang punycode.
func Hostname(s string) (string, error) {
	s = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
	if s == "" || len(s) > 253 || strings.ContainsAny(s, " /\\:@\r\n\t*") {
		return "", errors.New("domain không hợp lệ")
	}
	if _, err := netip.ParseAddr(s); err == nil {
		return "", errors.New("phải là tên miền, không nhận địa chỉ IP")
	}
	if err := SingleLine(s, 253); err != nil {
		return "", errors.New("domain không hợp lệ")
	}
	for _, z := range platformZones {
		if s == z || strings.HasSuffix(s, "."+z) {
			return "", errors.New("không dùng được domain của LenVPS")
		}
	}
	if !isASCII(s) {
		return s, nil
	}
	labels := strings.Split(s, ".")
	if len(labels) < 2 {
		return "", errors.New("domain phải có ít nhất hai phần, ví dụ shop.vn")
	}
	for _, l := range labels {
		if !labelRe.MatchString(l) {
			return "", errors.New("domain không hợp lệ")
		}
	}
	if !tldRe.MatchString(labels[len(labels)-1]) {
		return "", errors.New("đuôi domain không hợp lệ")
	}
	return s, nil
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}
