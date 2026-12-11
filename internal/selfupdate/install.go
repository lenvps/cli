package selfupdate

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ManagedBy cho biết binary do trình quản lý gói cài (khi đó nâng cấp bằng trình đó).
func ManagedBy(exe string) string {
	p := filepath.ToSlash(exe)
	switch {
	case strings.Contains(p, "/Cellar/") || strings.Contains(p, "/homebrew/"):
		return "brew upgrade lenvps"
	case strings.Contains(strings.ToLower(p), "/scoop/apps/"):
		return "scoop update lenvps"
	}
	return ""
}

// Install tải file của nền tảng vào cạnh exe, kiểm SHA-256, rồi mới thay exe.
// Không bao giờ ghi đè exe trước khi kiểm xong: file tạm được đổi tên một lần.
func (f *Fetcher) Install(ctx context.Context, want File, exe string) error {
	dir := filepath.Dir(exe)
	tmp, err := os.CreateTemp(dir, ".lenvps-upgrade-*")
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("không ghi được vào %s: cài lại bằng cách đã dùng lúc cài (Homebrew, Scoop) hoặc tải từ https://github.com/lenvps/cli/releases", dir)
	}
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	n, err := f.Get(ctx, want.Name, want.Size, io.MultiWriter(tmp, h))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := checkSum(want, n, h.Sum(nil)); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	return replace(tmp.Name(), exe)
}

func replace(src, exe string) error {
	if runtime.GOOS != "windows" {
		return os.Rename(src, exe)
	}
	// Windows không thay được file .exe đang chạy, chỉ đổi tên được: dời bản cũ sang .old.
	old := exe + ".old"
	_ = os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(src, exe); err != nil {
		_ = os.Rename(old, exe)
		return err
	}
	return nil
}
