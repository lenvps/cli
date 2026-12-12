package deploy

import (
	"context"
	"errors"
	"time"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/logstream"
	"github.com/lenvps/cli/internal/output"
)

// followBuildLog in log build ra stderr tới khi build xong, cùng cơ chế với `logs --build -f`.
// stderr để stdout chỉ còn kết quả (quan trọng khi --json). Không đọc được log (máy chủ chưa có
// lệnh đọc log, lỗi khác) thì chỉ báo: --wait vẫn theo dõi trạng thái như cũ.
func followBuildLog(a *app.App, c *api.Client, id string, deadline time.Time) error {
	ctx, cancel := context.WithDeadline(a.Ctx, deadline)
	defer cancel()
	note := func(s string) { a.P.Notef("%s", s) }
	r := logstream.Reader{Client: c, Sleep: a.Sleep, Notify: note, Follow: true}
	p := &logstream.Printer{W: a.Stderr, Kind: logstream.Build, Color: output.IsTerminal(a.Stderr), Notify: note}
	src := logstream.Source{Kind: logstream.Build, Path: api.Path("deployments", id, "logs", "build")}
	err := r.Run(ctx, src, p.Page)
	switch {
	case err == nil:
		return nil
	case a.Ctx.Err() != nil:
		return a.Ctx.Err() // Ctrl-C: dừng hẳn như trước
	case ctx.Err() != nil:
		return nil // quá --timeout: Wait báo lỗi hết giờ
	case errors.Is(err, &api.Error{Status: 404}):
		a.P.Notef("Máy chủ chưa hỗ trợ đọc log build: chỉ theo dõi trạng thái.")
	default:
		a.P.Warnf("không đọc được log build (%s): chỉ theo dõi trạng thái", output.S(err.Error()))
	}
	return nil
}
