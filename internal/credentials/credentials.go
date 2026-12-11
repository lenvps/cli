// Package credentials giữ token của CLI: LENVPS_TOKEN (CI), kho khoá hệ điều hành, hoặc file 0600.
//
// Token lưu theo từng máy chủ (origin của API), nên đổi --api-url sang máy khác không bao giờ
// gửi token của máy này đi.
package credentials

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zalando/go-keyring"
)

// EnvToken là biến môi trường chứa token cho CI.
const EnvToken = "LENVPS_TOKEN"

// keyringService là tên mục trong kho khoá.
const keyringService = "lenvps-cli"

// Tiền tố token theo docs/API.md: lvc_ là token CLI của người dùng, lvp_ là token project cho CI.
const (
	PrefixCLI     = "lvc_"
	PrefixProject = "lvp_"
)

// Source cho biết token lấy từ đâu.
type Source string

const (
	SourceNone    Source = ""
	SourceEnv     Source = "env"
	SourceKeyring Source = "keyring"
	SourceFile    Source = "file"
)

// Label là tên nguồn để hiện cho người dùng.
func (s Source) Label() string {
	switch s {
	case SourceEnv:
		return "biến LENVPS_TOKEN"
	case SourceKeyring:
		return "kho khoá của hệ điều hành"
	case SourceFile:
		return "file credentials (0600)"
	}
	return "chưa có"
}

// Credential là thứ lưu cho một máy chủ. Không bao giờ in Token.
type Credential struct {
	Token     string    `json:"token"`
	TokenID   string    `json:"token_id,omitempty"`
	ExpiresAt time.Time `json:"expires_at,omitzero"`
}

// Kind trả "cli" hoặc "project" theo tiền tố token.
func (c Credential) Kind() string {
	if strings.HasPrefix(c.Token, PrefixProject) {
		return "project"
	}
	return "cli"
}

// ErrNotLoggedIn: không có token nào cho máy chủ này.
var ErrNotLoggedIn = errors.New("chưa đăng nhập")

// Store đọc và ghi token. Dir là thư mục cấu hình (chứa file credentials khi không có kho khoá).
type Store struct {
	Dir    string
	Getenv func(string) string
}

// Load tìm token cho origin: LENVPS_TOKEN trước (CI), rồi kho khoá, rồi file.
func (s *Store) Load(origin string) (Credential, Source, error) {
	if v := strings.TrimSpace(s.Getenv(EnvToken)); v != "" {
		if err := CheckFormat(v, PrefixProject, PrefixCLI); err != nil {
			return Credential{}, SourceEnv, fmt.Errorf("LENVPS_TOKEN sai định dạng: phải là token project lvp_… tạo trên web")
		}
		return Credential{Token: v}, SourceEnv, nil
	}
	if c, ok := s.fromKeyring(origin); ok {
		return c, SourceKeyring, nil
	}
	c, ok, err := s.fromFile(origin)
	if err != nil {
		return Credential{}, SourceFile, err
	}
	if ok {
		return c, SourceFile, nil
	}
	return Credential{}, SourceNone, ErrNotLoggedIn
}

func (s *Store) fromKeyring(origin string) (Credential, bool) {
	raw, err := s.keyringGet(origin)
	if err != nil {
		// Không có mục, hoặc máy không có kho khoá (Linux không có Secret Service): thử file.
		return Credential{}, false
	}
	var c Credential
	if json.Unmarshal([]byte(raw), &c) != nil || CheckFormat(c.Token, PrefixCLI) != nil {
		return Credential{}, false
	}
	return c, true
}

// Save lưu token CLI vào kho khoá; không có kho khoá thì vào file 0600.
func (s *Store) Save(origin string, c Credential) (Source, error) {
	if err := CheckFormat(c.Token, PrefixCLI); err != nil {
		return SourceNone, errors.New("máy chủ trả token sai định dạng: không lưu")
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return SourceNone, err
	}
	if s.keyringSet(origin, string(raw)) == nil {
		// Đã vào kho khoá: bỏ bản cũ trong file (nếu có) để không còn token nằm trên đĩa.
		_ = s.removeFromFile(origin)
		return SourceKeyring, nil
	}
	if err := s.saveToFile(origin, c); err != nil {
		return SourceNone, err
	}
	return SourceFile, nil
}

// Delete xoá token của origin khỏi kho khoá và file.
func (s *Store) Delete(origin string) error {
	if err := s.removeFromFile(origin); err != nil {
		return fmt.Errorf("không xoá được token trong %s: %w", s.FilePath(), err)
	}
	kerr := s.keyringDelete(origin)
	if kerr == nil || errors.Is(kerr, keyring.ErrNotFound) {
		return nil
	}
	// Xoá lỗi: nếu vẫn đọc được mục đó thì token còn nằm trong kho khoá, phải báo.
	if _, err := s.keyringGet(origin); err == nil {
		return fmt.Errorf("không xoá được token trong kho khoá: %w", kerr)
	}
	return nil
}

// CheckFormat kiểm token: tiền tố đúng và 43 ký tự base64url (32 byte), như libs/crypto.
func CheckFormat(tok string, prefixes ...string) error {
	for _, p := range prefixes {
		body, ok := strings.CutPrefix(tok, p)
		if !ok {
			continue
		}
		if len(body) == base64.RawURLEncoding.EncodedLen(32) {
			if _, err := base64.RawURLEncoding.DecodeString(body); err == nil {
				return nil
			}
		}
	}
	return errors.New("token sai định dạng")
}
