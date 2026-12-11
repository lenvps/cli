// Package cmdutil chứa phần dùng chung của các lệnh: kiểm đối số, định dạng thời gian, nhãn.
package cmdutil

import (
	"fmt"
	"time"

	"github.com/lenvps/cli/internal/validate"
	"github.com/spf13/cobra"
)

// UsageError: gõ sai lệnh, thiếu đối số. Thoát mã 2.
type UsageError struct{ Msg string }

func (e *UsageError) Error() string { return e.Msg }

// Usagef tạo UsageError.
func Usagef(format string, a ...any) error { return &UsageError{Msg: fmt.Sprintf(format, a...)} }

// NoArgs: lệnh không nhận đối số.
func NoArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return Usagef("lệnh `%s` không nhận đối số %q (xem `%s --help`)", cmd.CommandPath(), args[0], cmd.CommandPath())
	}
	return nil
}

// ExactArgs: đúng n đối số.
func ExactArgs(n int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) != n {
			return Usagef("cách dùng: %s", cmd.UseLine())
		}
		return nil
	}
}

// RangeArgs: từ lo tới hi đối số.
func RangeArgs(lo, hi int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) < lo || len(args) > hi {
			return Usagef("cách dùng: %s", cmd.UseLine())
		}
		return nil
	}
}

// MinArgs: ít nhất n đối số.
func MinArgs(n int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) < n {
			return Usagef("cách dùng: %s", cmd.UseLine())
		}
		return nil
	}
}

// Ago in khoảng thời gian dễ đọc: "5 phút trước".
func Ago(t time.Time, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "vừa xong"
	case d < time.Hour:
		return fmt.Sprintf("%d phút trước", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d giờ trước", int(d/time.Hour))
	}
	return t.Local().Format("02/01/2006 15:04")
}

// Short rút gọn ID/commit cho bảng.
func Short(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// statusLabel: nhãn tiếng Việt của trạng thái deployment và domain.
var statusLabel = map[string]string{
	"queued": "đang chờ", "building": "đang build", "deploying": "đang deploy", "active": "đang chạy",
	"failed": "hỏng", "canceled": "đã huỷ", "superseded": "đã thay",
	"pending": "chờ xác minh", "verified": "đã xác minh", "issued": "đã cấp",
}

// Status trả nhãn tiếng Việt, giữ nguyên nếu không biết.
func Status(s string) string {
	if v, ok := statusLabel[s]; ok {
		return v
	}
	return s
}

// CheckID kiểm ID máy chủ trả về trước khi ghi vào file hay dùng tiếp.
func CheckID(id string) error {
	if !validate.UUID(id) {
		return fmt.Errorf("máy chủ trả ID không hợp lệ")
	}
	return nil
}

// NotSupportedError: lệnh đã có tên trong thiết kế nhưng API chưa có.
type NotSupportedError struct{ Command string }

func (e *NotSupportedError) Error() string {
	return fmt.Sprintf("lệnh `%s` chưa hỗ trợ: API cho việc này chưa có trong docs/API.md. Tạm thời dùng giao diện web", e.Command)
}
