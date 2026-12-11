package commands

import (
	"context"
	"errors"
	"strings"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/lenvps/cli/internal/output"
)

// Mã thoát: 0 xong, 1 lỗi, 2 gõ sai lệnh hay cờ, 130 bị Ctrl-C.
const (
	exitError    = 1
	exitUsage    = 2
	exitCanceled = 130
)

func usageErr(msg string) error { return &cmdutil.UsageError{Msg: msg} }

// translateFlagError dịch lỗi tiếng Anh của pflag sang tiếng Việt.
func translateFlagError(err error) string {
	msg := err.Error()
	for en, vi := range map[string]string{
		"unknown shorthand flag: ": "cờ không tồn tại: ",
		"unknown flag: ":           "cờ không tồn tại: ",
		"flag needs an argument: ": "cờ cần giá trị: ",
		"invalid argument ":        "giá trị cờ không hợp lệ: ",
		"bad flag syntax: ":        "cờ viết sai: ",
	} {
		if strings.HasPrefix(msg, en) {
			return vi + strings.TrimPrefix(msg, en)
		}
	}
	return msg
}

// reportError in lỗi ra stderr (dạng JSON khi có --json) và chọn mã thoát.
func reportError(a *app.App, err error) int {
	code := exitError
	var ue *cmdutil.UsageError
	switch {
	case errors.Is(err, context.Canceled):
		code = exitCanceled
	case errors.As(err, &ue):
		code = exitUsage
	case strings.HasPrefix(err.Error(), "unknown command "):
		// Lỗi của cobra khi gõ sai tên lệnh.
		name, _, _ := strings.Cut(strings.TrimPrefix(err.Error(), "unknown command "), " for ")
		err = errors.New("lệnh không tồn tại: " + strings.Trim(name, `"`) + " (xem `lenvps --help`)")
		code = exitUsage
	}
	p := a.Printer()
	if a.JSON {
		_ = (&output.Printer{Out: p.Err}).PrintJSON(errorJSON(err))
		return code
	}
	p.Notef("Lỗi: %s", output.S(err.Error()))
	return code
}

type jsonError struct {
	Error     string `json:"error"`
	Code      string `json:"code,omitempty"`
	Status    int    `json:"status,omitempty"`
	Field     string `json:"field,omitempty"`
	RequestID string `json:"request_id,omitempty"`
	ReauthURL string `json:"reauth_url,omitempty"`
}

func errorJSON(err error) jsonError {
	j := jsonError{Error: err.Error()}
	var ae *api.Error
	if errors.As(err, &ae) {
		j.Code, j.Status, j.Field, j.RequestID, j.ReauthURL = ae.Code, ae.Status, ae.Field, ae.RequestID, ae.ReauthURL
	}
	var ue *cmdutil.UsageError
	if errors.As(err, &ue) {
		j.Code = "usage"
	}
	var ns *cmdutil.NotSupportedError
	if errors.As(err, &ns) {
		j.Code = "not_supported"
	}
	return j
}
