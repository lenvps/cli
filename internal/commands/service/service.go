// Package service: thêm, xem, chọn, sửa cấu hình và xoá service.
package service

import (
	"fmt"
	"strings"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/lenvps/cli/internal/linkfile"
	"github.com/lenvps/cli/internal/output"
	"github.com/spf13/cobra"
)

// Commands trả `service` và `add`.
func Commands(a *app.App) []*cobra.Command {
	return []*cobra.Command{serviceCmd(a), addCmd(a)}
}

func serviceCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "service",
		Aliases: []string{"services", "svc"},
		Short:   "Service của project: list, use, info, set, delete",
		RunE:    func(*cobra.Command, []string) error { return runList(a) },
	}
	list := &cobra.Command{Use: "list", Aliases: []string{"ls"}, Short: "Liệt kê service",
		RunE: func(*cobra.Command, []string) error { return runList(a) }}
	use := &cobra.Command{Use: "use <slug|ID>", Short: "Chọn service mặc định cho thư mục đã link", Args: cmdutil.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error { return runUse(a, args[0]) }}
	info := &cobra.Command{Use: "info", Short: "Xem cấu hình service",
		RunE: func(*cobra.Command, []string) error { return runInfo(a) }}
	var cf configFlags
	set := &cobra.Command{Use: "set", Short: "Sửa cấu hình service (chỉ các cờ được gõ)",
		Example: "  lenvps service set --port 3000 --health-path /healthz --memory 512\n" +
			`  lenvps service set --start-command '["node","server.js"]'`,
		RunE: func(c *cobra.Command, _ []string) error { return runSet(a, c, &cf) }}
	cf.register(set)
	del := &cobra.Command{Use: "delete", Aliases: []string{"rm"}, Short: "Xoá service (cần đăng nhập Google lại trên web)",
		RunE: func(*cobra.Command, []string) error { return runDelete(a) }}
	for _, c := range []*cobra.Command{cmd, list, use} {
		a.AddTargetFlags(c, app.FlagProject)
	}
	for _, c := range []*cobra.Command{info, set, del} {
		a.AddTargetFlags(c, app.FlagProject|app.FlagService)
	}
	cmd.AddCommand(list, use, info, set, del)
	return cmd
}

func listServices(a *app.App) (app.Target, []api.Service, error) {
	t, err := a.Resolve(false)
	if err != nil {
		return t, nil, err
	}
	c, _ := a.Client()
	svcs, err := api.ListAll[api.Service](a.Ctx, c, api.Path("projects", t.ProjectID, "services"), nil)
	return t, svcs, err
}

func runList(a *app.App) error {
	t, svcs, err := listServices(a)
	if err != nil {
		return err
	}
	return a.Output(api.List[api.Service]{Items: svcs}, func() {
		if len(svcs) == 0 {
			a.P.Println("Project chưa có service nào. Thêm bằng: lenvps add --repo owner/tên")
			return
		}
		rows := make([][]string, 0, len(svcs))
		for _, s := range svcs {
			mark := ""
			if s.ID == t.ServiceID {
				mark = "*"
			}
			rows = append(rows, []string{mark, s.Slug, s.Name, sourceText(s.Source), s.ID})
		}
		a.P.Table([]string{"", "SLUG", "TÊN", "NGUỒN", "ID"}, rows)
	})
}

func sourceText(s api.ServiceSource) string {
	if s.Kind == "image" {
		return s.Image
	}
	return s.Repo
}

func runUse(a *app.App, v string) error {
	link, dir, err := a.Link()
	if err != nil {
		return err
	}
	t, svcs, err := listServices(a)
	if err != nil {
		return err
	}
	if t.ProjectID != link.ProjectID {
		return cmdutil.Usagef("service use chỉ đổi service của project đã link ở %s", dir)
	}
	for _, s := range svcs {
		if s.ID != v && s.Slug != v {
			continue
		}
		if err := cmdutil.CheckID(s.ID); err != nil {
			return err
		}
		link.ServiceID = s.ID
		if _, err := linkfile.Write(dir, link); err != nil {
			return err
		}
		return a.Output(s, func() { a.P.Printf("Thư mục %s giờ dùng service %s.\n", dir, output.S(s.Slug)) })
	}
	return fmt.Errorf("không có service %q trong project", v)
}

func getService(a *app.App) (api.Service, error) {
	t, err := a.Resolve(true)
	if err != nil {
		return api.Service{}, err
	}
	c, _ := a.Client()
	var s api.Service
	err = c.Get(a.Ctx, api.Path("services", t.ServiceID), nil, &s)
	return s, err
}

func runInfo(a *app.App) error {
	s, err := getService(a)
	if err != nil {
		return err
	}
	return a.Output(s, func() { printInfo(a, s) })
}

func printInfo(a *app.App, s api.Service) {
	rows := [][]string{
		{"Slug", s.Slug}, {"Tên", s.Name}, {"ID", s.ID},
		{"Nguồn", s.Source.Kind + " " + sourceText(s.Source)},
		{"Thư mục gốc", s.Source.RootDir}, {"Dockerfile", s.Source.Dockerfile},
		{"Lệnh build", s.Build.Command},
		{"Lệnh chạy", strings.Join(s.Run.StartCmd, " ")},
		{"Lệnh migration", strings.Join(s.Run.MigrationCmd, " ")},
		{"Cổng", fmt.Sprint(s.Run.Port)}, {"Kiểm sức khoẻ", s.Run.HealthPath},
		{"Chạy nền", map[bool]string{true: "có", false: "không"}[s.Run.Worker]},
		{"CPU", fmt.Sprintf("%d milli", s.Run.CPUMillis)}, {"RAM", fmt.Sprintf("%d MB", s.Run.MemoryMB)},
	}
	for _, v := range s.Volumes {
		rows = append(rows, []string{"Volume", fmt.Sprintf("%s → %s (%d GB)", v.Name, v.MountPath, v.SizeGB)})
	}
	for i := range rows {
		rows[i][1] = output.Dash(rows[i][1])
	}
	a.P.Table([]string{"MỤC", "GIÁ TRỊ"}, rows)
}

func runSet(a *app.App, cmd *cobra.Command, cf *configFlags) error {
	body, err := cf.patch(cmd)
	if err != nil {
		return err
	}
	if len(body) == 0 {
		return cmdutil.Usagef("chưa có cờ nào để đổi (xem `lenvps service set --help`)")
	}
	t, err := a.Resolve(true)
	if err != nil {
		return err
	}
	c, _ := a.Client()
	var s api.Service
	if err := c.Patch(a.Ctx, api.Path("services", t.ServiceID), body, &s); err != nil {
		return err
	}
	return a.Output(s, func() {
		a.P.Printf("Đã lưu cấu hình của %s. Cấu hình mới áp dụng ở lần deploy sau: lenvps deploy\n", output.S(s.Slug))
	})
}

func runDelete(a *app.App) error {
	s, err := getService(a)
	if err != nil {
		return err
	}
	if err := a.Confirm(fmt.Sprintf("Xoá service %s ở MỌI môi trường, kể cả volume và dữ liệu?", output.S(s.Slug))); err != nil {
		return err
	}
	c, _ := a.Client()
	if err := c.Delete(a.Ctx, api.Path("services", s.ID), nil); err != nil {
		return err
	}
	return a.Output(map[string]any{"deleted": true, "service": s}, func() { a.P.Printf("Đã xoá service %s.\n", output.S(s.Slug)) })
}
