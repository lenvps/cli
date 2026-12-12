// Package logs: lệnh `lenvps logs`, đọc log chạy, log build, log mạng (docs/API.md mục 9, Log).
package logs

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/lenvps/cli/internal/commands/deploy"
	"github.com/lenvps/cli/internal/logstream"
	"github.com/lenvps/cli/internal/validate"
	"github.com/spf13/cobra"
)

// Command trả lệnh `logs`.
func Command(a *app.App) *cobra.Command {
	var f flags
	cmd := &cobra.Command{
		Use:   "logs",
		Short: "Xem log chạy, log build, log mạng của service",
		Long: "Xem log của service ở môi trường đang chọn.\n\n" +
			"Mặc định là log chạy (stdout, stderr của container): in các dòng mới nhất, hoặc từ --since.\n" +
			"Log build đọc từ đầu, của deployment mới nhất nếu không có --deployment.\n" +
			"--follow theo dõi tiếp (Ctrl-C để dừng); log build và log của bản đã thôi chạy tự dừng khi hết.",
		Example: "  lenvps logs -f\n" +
			"  lenvps logs --build -f\n" +
			"  lenvps logs --since 2h --filter timeout\n" +
			"  lenvps logs --http --status 5xx\n" +
			"  lenvps logs --deployment 6f1c2a9b --json",
		RunE: func(*cobra.Command, []string) error { return run(a, &f) },
	}
	fl := cmd.Flags()
	fl.StringVar(&f.deployment, "deployment", "", "Deployment: ID, hoặc 8 ký tự đầu như cột ID của lenvps deployments")
	fl.BoolVar(&f.build, "build", false, "Log build")
	fl.BoolVar(&f.deploy, "deploy", false, "Log chạy của container (mặc định)")
	fl.BoolVar(&f.http, "http", false, "Log mạng: request proxy nhận (giờ, method, mã, thời gian, đường dẫn, IP)")
	fl.BoolVarP(&f.follow, "follow", "f", false, "Theo dõi log mới tới khi Ctrl-C")
	fl.StringVar(&f.since, "since", "", "Từ lúc nào: khoảng lùi (30m, 2h, 7d) hoặc mốc RFC 3339, trong 30 ngày")
	fl.StringVar(&f.filter, "filter", "", "Chỉ hiện dòng chứa chuỗi này (không phân biệt hoa thường, tối đa 100 ký tự)")
	fl.StringVar(&f.status, "status", "", "Log mạng: lọc mã trạng thái, ví dụ 5xx hoặc 404")
	a.AddTargetFlags(cmd, app.FlagProject|app.FlagEnvironment|app.FlagService)
	return cmd
}

func run(a *app.App, f *flags) error {
	o, err := f.check(time.Now())
	if err != nil {
		return err
	}
	c, err := a.Client()
	if err != nil {
		return err
	}
	src, err := source(a, f.deployment, o)
	if err != nil {
		return err
	}
	note := func(s string) { a.P.Notef("%s", s) }
	r := logstream.Reader{Client: c, Sleep: a.Sleep, Notify: note, Follow: f.follow}
	p := &logstream.Printer{W: a.P.Raw, Kind: o.kind, JSON: a.JSON, Color: a.P.OutTTY, Notify: note}
	if o.kind == logstream.Build {
		p.Match = o.filter // API không lọc log build: lọc ngay trên máy
	}
	err = r.Run(a.Ctx, src, p.Page)
	if f.follow && errors.Is(err, context.Canceled) && a.Ctx.Err() != nil {
		return nil // Ctrl-C khi theo dõi là cách dừng bình thường
	}
	return err
}

// source chọn route log và bộ lọc. Có --deployment: đọc theo deployment. Không có: log chạy, log
// mạng đọc theo service ở môi trường đang chọn; log build đọc của deployment mới nhất.
func source(a *app.App, ref string, o opts) (logstream.Source, error) {
	src := logstream.Source{Kind: o.kind, Query: url.Values{}, Tail: o.kind != logstream.Build && o.since.IsZero()}
	if !o.since.IsZero() {
		src.Query.Set("since", o.since.UTC().Format(time.RFC3339))
	}
	if o.filter != "" && o.kind != logstream.Build {
		src.Query.Set("q", o.filter)
	}
	if o.status != "" {
		src.Query.Set("status", o.status)
	}
	if validate.UUID(ref) {
		src.Path = api.Path("deployments", ref, "logs", string(o.kind))
		return src, nil
	}
	t, err := a.Resolve(true)
	if err != nil {
		return src, err
	}
	if ref == "" && o.kind != logstream.Build {
		src.Path = api.Path("services", t.ServiceID, "logs", string(o.kind))
		src.Query.Set("environment_id", t.EnvironmentID)
		return src, nil
	}
	id, err := findDeployment(a, t, ref)
	if err != nil {
		return src, err
	}
	src.Path = api.Path("deployments", id, "logs", string(o.kind))
	return src, nil
}

// findDeployment: ref rỗng là deployment mới nhất; không thì tìm theo tiền tố như `rollback [ID]`.
func findDeployment(a *app.App, t app.Target, ref string) (string, error) {
	ds, err := deploy.History(a, t, 100)
	if err != nil {
		return "", err
	}
	var d api.Deployment
	switch {
	case ref != "":
		if d, err = deploy.Pick(ds, ref); err != nil {
			return "", err
		}
	case len(ds) == 0:
		return "", errors.New("service chưa có deployment nào ở môi trường này: deploy bằng `lenvps deploy`")
	default:
		d = ds[0]
	}
	return d.ID, cmdutil.CheckID(d.ID)
}
