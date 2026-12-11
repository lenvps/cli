// Lệnh lenvps: dòng lệnh của LenVPS cho máy khách và CI. Chỉ gọi API công khai /api/v1.

// Bật chế độ FIPS 140-3 của Go (CLAUDE.md, mục Mật mã): TLS và chữ ký chỉ dùng thuật toán được duyệt.
//go:debug fips140=on

package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/lenvps/cli/internal/commands"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := commands.Run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
