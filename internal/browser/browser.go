// Package browser mở link trên trình duyệt mặc định. Chỉ mở https:// (và http://localhost khi dev),
// không bao giờ mở file:, javascript: hay lệnh tuỳ ý.
package browser

import (
	"errors"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
)

// Open mở u. Lỗi không nghiêm trọng: người dùng vẫn có link in sẵn để tự mở.
func Open(u string) error {
	if err := Check(u); err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// Check chỉ nhận link https://, hoặc http:// tới localhost / 127.0.0.1.
func Check(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || strings.ContainsAny(raw, " \t\r\n\"'`") {
		return errors.New("link không hợp lệ: không mở")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return nil
	case "http":
		if h := u.Hostname(); h == "localhost" || h == "127.0.0.1" || h == "::1" {
			return nil
		}
	}
	return errors.New("chỉ mở link https://")
}
