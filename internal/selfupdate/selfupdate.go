// Package selfupdate tải bản CLI mới và chỉ cài khi kiểm xong chữ ký và SHA-256.
//
// Bản phát hành gồm manifest.json (phiên bản, tên file, kích thước, SHA-256 của từng nền tảng)
// và manifest.json.sig (chữ ký Ed25519 của đúng các byte manifest, base64). Khoá công khai nhúng
// trong binary lúc build. Chữ ký bảo vệ cả số phiên bản, nên không ai hạ được bản cũ có lỗ hổng.
package selfupdate

import (
	"context"
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// PublicKeys: khoá công khai Ed25519 (base64, cách nhau dấu phẩy để xoay khoá), gán lúc build:
// -ldflags "-X github.com/lenvps/cli/internal/selfupdate.PublicKeys=…". Trống là chưa có khoá.
var PublicKeys = ""

// DefaultReleaseURL: thư mục chứa manifest của bản mới nhất.
const DefaultReleaseURL = "https://github.com/lenvps/cli/releases/latest/download"

const (
	maxManifest = 1 << 20
	maxBinary   = 200 << 20
)

// File là một bản build cho một nền tảng.
type File struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Manifest mô tả một bản phát hành.
type Manifest struct {
	Version string `json:"version"`
	Files   []File `json:"files"`
}

var (
	versionRe = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	nameRe    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	shaRe     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Keys đọc khoá nhúng trong binary.
func Keys() ([]ed25519.PublicKey, error) {
	var keys []ed25519.PublicKey
	for _, s := range strings.Split(PublicKeys, ",") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil || len(b) != ed25519.PublicKeySize {
			return nil, errors.New("khoá công khai phát hành nhúng trong binary bị hỏng")
		}
		keys = append(keys, ed25519.PublicKey(b))
	}
	return keys, nil
}

// Verify kiểm chữ ký của manifest với một trong các khoá, rồi mới đọc nội dung.
func Verify(manifest, sig []byte, keys []ed25519.PublicKey) (*Manifest, error) {
	if len(keys) == 0 {
		return nil, errors.New("không có khoá công khai để kiểm chữ ký")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || len(raw) != ed25519.SignatureSize {
		return nil, errors.New("chữ ký của bản phát hành sai định dạng")
	}
	ok := false
	for _, k := range keys {
		ok = ok || ed25519.Verify(k, manifest, raw)
	}
	if !ok {
		return nil, errors.New("chữ ký của bản phát hành KHÔNG hợp lệ: không cài")
	}
	var m Manifest
	if err := json.Unmarshal(manifest, &m); err != nil {
		return nil, errors.New("manifest hỏng")
	}
	if !versionRe.MatchString(m.Version) {
		return nil, errors.New("manifest có số phiên bản lạ")
	}
	for _, f := range m.Files {
		if !nameRe.MatchString(f.Name) || !shaRe.MatchString(f.SHA256) || f.Size <= 0 || f.Size > maxBinary {
			return nil, errors.New("manifest có mục file không hợp lệ")
		}
	}
	return &m, nil
}

// For chọn file của nền tảng.
func (m *Manifest) For(goos, goarch string) (File, error) {
	for _, f := range m.Files {
		if f.OS == goos && f.Arch == goarch {
			return f, nil
		}
	}
	return File{}, fmt.Errorf("bản %s chưa có cho %s/%s", m.Version, goos, goarch)
}

// Newer cho biết a mới hơn b (dạng x.y.z). b = "dev" thì coi như cũ hơn mọi bản.
func Newer(a, b string) bool {
	if b == "dev" {
		return versionRe.MatchString(a)
	}
	pa, pb := strings.Split(a, "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < 3; i++ {
		x, y := num(pa, i), num(pb, i)
		if x != y {
			return x > y
		}
	}
	return false
}

func num(p []string, i int) int {
	if i >= len(p) {
		return 0
	}
	n, err := strconv.Atoi(p[i])
	if err != nil {
		return -1
	}
	return n
}

// Fetcher tải file phát hành qua https, chỉ theo chuyển hướng tới host được phép.
type Fetcher struct {
	Base    *url.URL
	HTTP    *http.Client
	Headers map[string]string
}

// allowedHosts: GitHub Releases chuyển hướng sang các host này để tải file.
var allowedHosts = map[string]bool{"github.com": true, "objects.githubusercontent.com": true, "release-assets.githubusercontent.com": true}

// NewFetcher kiểm địa chỉ phát hành: https, hoặc http://localhost khi thử.
func NewFetcher(raw string, tlsClient *http.Client) (*Fetcher, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" {
		return nil, errors.New("địa chỉ phát hành không hợp lệ")
	}
	h := u.Hostname()
	if u.Scheme != "https" && !(u.Scheme == "http" && (h == "localhost" || h == "127.0.0.1")) {
		return nil, errors.New("địa chỉ phát hành phải là https://")
	}
	hc := *tlsClient
	hc.Timeout = 10 * time.Minute
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("chuyển hướng quá nhiều lần")
		}
		if req.URL.Host == u.Host && req.URL.Scheme == u.Scheme {
			return nil
		}
		if req.URL.Scheme != "https" || !allowedHosts[req.URL.Hostname()] {
			return fmt.Errorf("chuyển hướng sang %s không được phép", req.URL.Host)
		}
		return nil
	}
	return &Fetcher{Base: u, HTTP: &hc}, nil
}

// Get tải base/name, tối đa limit byte, ghi vào w.
func (f *Fetcher) Get(ctx context.Context, name string, limit int64, w io.Writer) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.Base.String()+"/"+url.PathEscape(name), nil)
	if err != nil {
		return 0, err
	}
	for k, v := range f.Headers {
		req.Header.Set(k, v)
	}
	resp, err := f.HTTP.Do(req)
	if err != nil {
		return 0, fmt.Errorf("không tải được %s: %w", name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("không tải được %s: HTTP %d", name, resp.StatusCode)
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, limit+1))
	if err == nil && n > limit {
		err = fmt.Errorf("%s lớn hơn dự kiến", name)
	}
	return n, err
}

// Latest tải manifest và chữ ký, kiểm chữ ký trước khi tin bất cứ trường nào.
func (f *Fetcher) Latest(ctx context.Context, keys []ed25519.PublicKey) (*Manifest, error) {
	var man, sig strings.Builder
	if _, err := f.Get(ctx, "manifest.json", maxManifest, &man); err != nil {
		return nil, err
	}
	if _, err := f.Get(ctx, "manifest.json.sig", 4096, &sig); err != nil {
		return nil, err
	}
	return Verify([]byte(man.String()), []byte(sig.String()), keys)
}

// checkSum so kích thước và SHA-256 đã ký với file vừa tải.
func checkSum(want File, n int64, sum []byte) error {
	got := hex.EncodeToString(sum)
	if n != want.Size || subtle.ConstantTimeCompare([]byte(got), []byte(want.SHA256)) != 1 {
		return errors.New("file tải về không khớp kích thước hoặc SHA-256 đã ký: không cài")
	}
	return nil
}
