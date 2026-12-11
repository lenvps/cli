// Package pending giữ chỗ cho các lệnh có trong thiết kế (docs/KIEN-TRUC.md mục 12.3) nhưng
// API chưa có. Gọi là báo rõ "chưa hỗ trợ" và thoát mã 1, không giả vờ chạy.
package pending

import (
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/spf13/cobra"
)

var planned = []struct{ name, short string }{
	{"logs", "Log runtime, build, deploy, HTTP"},
	{"metrics", "CPU, RAM, mạng, số lần khởi động lại"},
	{"run", "Chạy lệnh trên máy mình với biến của service"},
	{"connect", "Mở công cụ database qua cổng TCP"},
	{"ssh", "Mở shell trong container"},
	{"db", "Xem dữ liệu, quản lý tài khoản database dựng sẵn"},
	{"up", "Đóng gói thư mục trên máy rồi deploy, không cần GitHub"},
	{"usage", "Chi phí tạm tính tháng này"},
	{"invoices", "Hoá đơn và thanh toán"},
	{"template", "Tìm, xem, kiểm mẫu dựng sẵn"},
}

// Commands trả các lệnh giữ chỗ.
func Commands(_ *app.App) []*cobra.Command {
	cmds := make([]*cobra.Command, 0, len(planned))
	for _, p := range planned {
		name := p.name
		cmds = append(cmds, &cobra.Command{
			Use:   name,
			Short: p.short + " (chưa hỗ trợ)",
			// Nhận mọi cờ và đối số để luôn trả đúng thông báo "chưa hỗ trợ" (--json vẫn có tác dụng).
			FParseErrWhitelist: cobra.FParseErrWhitelist{UnknownFlags: true},
			Args:               cobra.ArbitraryArgs,
			RunE: func(*cobra.Command, []string) error {
				return &cmdutil.NotSupportedError{Command: name}
			},
		})
	}
	return cmds
}
