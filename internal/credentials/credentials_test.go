package credentials

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

const origin = "https://app.lenvps.com"

var (
	cliTok  = PrefixCLI + strings.Repeat("A", 43)
	projTok = PrefixProject + strings.Repeat("B", 43)
)

func newStore(t *testing.T, env map[string]string) *Store {
	t.Helper()
	return &Store{Dir: filepath.Join(t.TempDir(), "lenvps"), Getenv: func(k string) string { return env[k] }}
}

func TestKeyringPreferred(t *testing.T) {
	keyring.MockInit()
	s := newStore(t, nil)
	src, err := s.Save(origin, Credential{Token: cliTok, ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil || src != SourceKeyring {
		t.Fatalf("%v %v", src, err)
	}
	if _, err := os.Stat(s.FilePath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("đã có kho khoá thì không được ghi token ra file")
	}
	c, src, err := s.Load(origin)
	if err != nil || src != SourceKeyring || c.Token != cliTok {
		t.Fatalf("%v %v", src, err)
	}
	// Máy chủ khác không thấy token của máy chủ này.
	if _, _, err := s.Load("https://other.example"); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("token lộ sang origin khác: %v", err)
	}
	if err := s.Delete(origin); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Load(origin); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("sau Delete vẫn còn token: %v", err)
	}
}

func TestFileFallbackIsPrivate(t *testing.T) {
	keyring.MockInitWithError(errors.New("không có Secret Service"))
	s := newStore(t, nil)
	src, err := s.Save(origin, Credential{Token: cliTok})
	if err != nil || src != SourceFile {
		t.Fatalf("%v %v", src, err)
	}
	st, err := os.Stat(s.FilePath())
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("quyền file %v, muốn 0600", st.Mode().Perm())
	}
	if dst, _ := os.Stat(s.Dir); runtime.GOOS != "windows" && dst.Mode().Perm() != 0o700 {
		t.Fatalf("quyền thư mục %v, muốn 0700", dst.Mode().Perm())
	}
	c, src, err := s.Load(origin)
	if err != nil || src != SourceFile || c.Token != cliTok {
		t.Fatalf("%v %v", src, err)
	}
}

func TestFileWithWidePermissionRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows dùng ACL")
	}
	keyring.MockInitWithError(errors.New("không có kho khoá"))
	s := newStore(t, nil)
	if _, err := s.Save(origin, Credential{Token: cliTok}); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []os.FileMode{0o644, 0o640, 0o604, 0o666} {
		os.Chmod(s.FilePath(), mode)
		_, _, err := s.Load(origin)
		if err == nil || !strings.Contains(err.Error(), "chmod 600") || strings.Contains(err.Error(), cliTok) {
			t.Fatalf("quyền %04o phải bị từ chối: %v", mode, err)
		}
	}
	// Logout vẫn xoá được token trong file quyền rộng.
	if err := s.Delete(origin); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.FilePath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("file chỉ có một token phải bị xoá hẳn")
	}
}

func TestFileSymlinkRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	keyring.MockInitWithError(errors.New("không có kho khoá"))
	s := newStore(t, nil)
	real := filepath.Join(t.TempDir(), "real")
	os.WriteFile(real, []byte(`{"credentials":{}}`), 0o600)
	os.MkdirAll(s.Dir, 0o700)
	if err := os.Symlink(real, s.FilePath()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Load(origin); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlink phải bị từ chối: %v", err)
	}
}

func TestEnvTokenWins(t *testing.T) {
	keyring.MockInit()
	s := newStore(t, map[string]string{EnvToken: projTok})
	s2 := &Store{Dir: s.Dir, Getenv: func(string) string { return "" }}
	if _, err := s2.Save(origin, Credential{Token: cliTok}); err != nil {
		t.Fatal(err)
	}
	c, src, err := s.Load(origin)
	if err != nil || src != SourceEnv || c.Token != projTok || c.Kind() != "project" {
		t.Fatalf("%v %v %v", src, c.Kind(), err)
	}
	bad := newStore(t, map[string]string{EnvToken: "ghp_abc"})
	_, _, err = bad.Load(origin)
	if err == nil || strings.Contains(err.Error(), "ghp_abc") {
		t.Fatalf("token sai định dạng phải bị từ chối mà không in lại: %v", err)
	}
}

func TestNoKeyringEnv(t *testing.T) {
	keyring.MockInit()
	s := newStore(t, map[string]string{EnvNoKeyring: "1"})
	src, err := s.Save(origin, Credential{Token: cliTok})
	if err != nil || src != SourceFile {
		t.Fatalf("%v %v", src, err)
	}
}

func TestSaveRejectsBadToken(t *testing.T) {
	keyring.MockInit()
	s := newStore(t, nil)
	if _, err := s.Save(origin, Credential{Token: "lvc_short"}); err == nil {
		t.Fatal("token sai định dạng không được lưu")
	}
}
