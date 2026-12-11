// Package buildinfo giữ phiên bản của CLI. Giá trị được gán lúc build bằng -ldflags -X.
package buildinfo

import (
	"fmt"
	"runtime"
)

var (
	// Version: số phiên bản, ví dụ 0.1.0. "dev" khi build tay.
	Version = "dev"
	// Commit: mã commit của bản build.
	Commit = ""
)

// Platform trả "<os>/<arch>" của máy đang chạy.
func Platform() string { return runtime.GOOS + "/" + runtime.GOARCH }

// UserAgent gửi kèm mọi request để api biết bản CLI (và báo khi bản quá cũ).
func UserAgent() string {
	return fmt.Sprintf("lenvps-cli/%s (%s)", Version, Platform())
}
