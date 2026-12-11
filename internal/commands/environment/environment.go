// Package environment: môi trường của project (mỗi môi trường theo một nhánh git).
package environment

import (
	"fmt"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/lenvps/cli/internal/linkfile"
	"github.com/lenvps/cli/internal/output"
	"github.com/lenvps/cli/internal/validate"
	"github.com/spf13/cobra"
)

// Command trả `environment` (mặc định liệt kê) với list, use, new, delete.
func Command(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "environment",
		Aliases: []string{"environments", "env"},
		Short:   "Môi trường theo nhánh: list, use, new, delete",
		RunE:    func(*cobra.Command, []string) error { return runList(a) },
	}
	list := &cobra.Command{Use: "list", Aliases: []string{"ls"}, Short: "Liệt kê môi trường của project",
		RunE: func(*cobra.Command, []string) error { return runList(a) }}
	use := &cobra.Command{Use: "use <slug|ID>", Short: "Chọn môi trường cho thư mục đã link", Args: cmdutil.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error { return runUse(a, args[0]) }}
	var branch string
	create := &cobra.Command{Use: "new <slug> --branch <nhánh>", Aliases: []string{"create"}, Short: "Tạo môi trường mới theo một nhánh",
		Args: cmdutil.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error { return runNew(a, args[0], branch) }}
	create.Flags().StringVar(&branch, "branch", "", "Nhánh git của môi trường (bắt buộc)")
	del := &cobra.Command{Use: "delete <slug|ID>", Aliases: []string{"rm"}, Short: "Xoá môi trường (không xoá được production)",
		Args: cmdutil.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error { return runDelete(a, args[0]) }}
	for _, c := range []*cobra.Command{cmd, list, use, create, del} {
		a.AddTargetFlags(c, app.FlagProject)
	}
	cmd.AddCommand(list, use, create, del)
	return cmd
}

func load(a *app.App) (app.Target, []api.Environment, error) {
	t, err := a.Resolve(false)
	if err != nil {
		return t, nil, err
	}
	c, _ := a.Client()
	envs, err := api.ListAll[api.Environment](a.Ctx, c, api.Path("projects", t.ProjectID, "environments"), nil)
	return t, envs, err
}

func find(envs []api.Environment, v string) (api.Environment, error) {
	for _, e := range envs {
		if e.ID == v || e.Slug == v {
			return e, nil
		}
	}
	return api.Environment{}, fmt.Errorf("không có môi trường %q trong project", v)
}

func runList(a *app.App) error {
	t, envs, err := load(a)
	if err != nil {
		return err
	}
	return a.Output(api.List[api.Environment]{Items: envs}, func() {
		rows := make([][]string, 0, len(envs))
		for _, e := range envs {
			mark, prod := "", ""
			if e.ID == t.EnvironmentID {
				mark = "*"
			}
			if e.IsProduction {
				prod = "production"
			}
			rows = append(rows, []string{mark, e.Slug, e.Branch, prod, e.ID})
		}
		a.P.Table([]string{"", "SLUG", "NHÁNH", "", "ID"}, rows)
	})
}

func runUse(a *app.App, v string) error {
	link, dir, err := a.Link()
	if err != nil {
		return err
	}
	t, envs, err := load(a)
	if err != nil {
		return err
	}
	if t.ProjectID != link.ProjectID {
		return cmdutil.Usagef("environment use chỉ đổi môi trường của project đã link ở %s", dir)
	}
	e, err := find(envs, v)
	if err != nil {
		return err
	}
	if err := cmdutil.CheckID(e.ID); err != nil {
		return err
	}
	link.EnvironmentID = e.ID
	if _, err := linkfile.Write(dir, link); err != nil {
		return err
	}
	return a.Output(e, func() {
		a.P.Printf("Thư mục %s giờ dùng môi trường %s (nhánh %s).\n", dir, output.S(e.Slug), output.S(e.Branch))
	})
}

func runNew(a *app.App, slug, branch string) error {
	if err := validate.EnvSlug(slug); err != nil {
		return cmdutil.Usagef("%v", err)
	}
	if err := validate.Branch(branch); err != nil {
		return cmdutil.Usagef("--branch: %v", err)
	}
	t, err := a.Resolve(false)
	if err != nil {
		return err
	}
	c, _ := a.Client()
	var e api.Environment
	if err := c.Post(a.Ctx, api.Path("projects", t.ProjectID, "environments"), map[string]string{"slug": slug, "branch": branch}, &e); err != nil {
		return err
	}
	return a.Output(e, func() {
		a.P.Printf("Đã tạo môi trường %s theo nhánh %s. Dùng: lenvps environment use %s\n", output.S(e.Slug), output.S(e.Branch), output.S(e.Slug))
	})
}

func runDelete(a *app.App, v string) error {
	_, envs, err := load(a)
	if err != nil {
		return err
	}
	e, err := find(envs, v)
	if err != nil {
		return err
	}
	if e.IsProduction {
		return cmdutil.Usagef("không xoá được môi trường production")
	}
	if err := a.Confirm(fmt.Sprintf("Xoá môi trường %s cùng mọi service đang chạy trong đó?", output.S(e.Slug))); err != nil {
		return err
	}
	c, _ := a.Client()
	if err := c.Delete(a.Ctx, api.Path("environments", e.ID), nil); err != nil {
		return err
	}
	return a.Output(map[string]any{"deleted": true, "environment": e}, func() {
		a.P.Printf("Đã xoá môi trường %s.\n", output.S(e.Slug))
	})
}
