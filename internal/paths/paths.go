// Package paths chọn thư mục cấu hình của CLI.
package paths

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ConfigDir: $LENVPS_CONFIG_DIR, hoặc $XDG_CONFIG_HOME/lenvps, hoặc ~/.config/lenvps.
// Dùng ~/.config trên mọi hệ điều hành cho giống nhau và dễ hướng dẫn.
func ConfigDir() (string, error) {
	if d := strings.TrimSpace(os.Getenv("LENVPS_CONFIG_DIR")); d != "" {
		return filepath.Abs(d)
	}
	if d := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); d != "" && filepath.IsAbs(d) {
		return filepath.Join(d, "lenvps"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", errors.New("không tìm thấy thư mục home để lưu cấu hình (đặt LENVPS_CONFIG_DIR)")
	}
	return filepath.Join(home, ".config", "lenvps"), nil
}

// EnsureDir tạo thư mục cấu hình quyền 0700 (chỉ chủ máy đọc được).
func EnsureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700)
}
