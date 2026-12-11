package project

import (
	"errors"
	"fmt"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/linkfile"
	"github.com/lenvps/cli/internal/output"
	"github.com/lenvps/cli/internal/validate"
	"github.com/spf13/cobra"
)

func linkCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "link",
		Short: "Gắn thư mục hiện tại với project, môi trường, service (lưu .lenvps/project.json)",
		Long: "Gắn thư mục hiện tại với project, môi trường và service.\n\n" +
			"File .lenvps/project.json chỉ chứa ID, không chứa bí mật, và được thêm vào .gitignore nếu thư mục có .gitignore.\n" +
			"Không có cờ thì CLI hỏi chọn (cần terminal).",
		RunE: func(*cobra.Command, []string) error { return runLink(a) },
	}
	a.AddTargetFlags(cmd, app.FlagWorkspace|app.FlagProject|app.FlagEnvironment|app.FlagService)
	return cmd
}

type linkResult struct {
	Dir         string          `json:"dir"`
	Link        linkfile.Link   `json:"link"`
	Project     api.Project     `json:"project"`
	Environment api.Environment `json:"environment"`
	Service     *api.Service    `json:"service,omitempty"`
}

func runLink(a *app.App) error {
	c, err := a.Client()
	if err != nil {
		return err
	}
	p, err := chooseProject(a, c)
	if err != nil {
		return err
	}
	env, err := chooseEnvironment(a, c, p.ID)
	if err != nil {
		return err
	}
	svc, err := chooseService(a, c, p.ID)
	if err != nil {
		return err
	}
	l := linkfile.Link{WorkspaceID: p.WorkspaceID, ProjectID: p.ID, EnvironmentID: env.ID}
	if svc != nil {
		l.ServiceID = svc.ID
	}
	gitignored, err := writeLink(a, l)
	if err != nil {
		return err
	}
	res := linkResult{Dir: a.Cwd, Link: l, Project: p, Environment: env, Service: svc}
	return a.Output(res, func() {
		a.P.Printf("Đã gắn %s → project %s, môi trường %s (nhánh %s)", a.Cwd, output.S(p.Slug), output.S(env.Slug), output.S(env.Branch))
		if svc != nil {
			a.P.Printf(", service %s", output.S(svc.Slug))
		}
		a.P.Println(".")
		if gitignored {
			a.P.Println("Đã thêm .lenvps/ vào .gitignore.")
		}
	})
}

// writeLink ghi file link vào thư mục hiện tại sau khi kiểm mọi ID.
func writeLink(a *app.App, l linkfile.Link) (bool, error) {
	if err := l.Validate(); err != nil {
		return false, fmt.Errorf("máy chủ trả dữ liệu không hợp lệ: %w", err)
	}
	return linkfile.Write(a.Cwd, l)
}

// chooseProject: --project (ID hoặc slug), hoặc hỏi chọn. Luôn đọc lại project từ máy chủ để
// workspace_id lấy từ máy chủ, không từ input.
func chooseProject(a *app.App, c *api.Client) (api.Project, error) {
	v := a.T.Project
	if v == "" {
		v = a.Getenv("LENVPS_PROJECT")
	}
	pid := ""
	switch {
	case validate.UUID(v):
		pid = v
	default:
		wid, err := a.WorkspaceID()
		if err != nil {
			return api.Project{}, err
		}
		ps, err := api.ListAll[api.Project](a.Ctx, c, api.Path("workspaces", wid, "projects"), nil)
		if err != nil {
			return api.Project{}, err
		}
		if pid, err = pickBySlug(a, "Chọn project", v, ps, func(p api.Project) (string, string) { return p.ID, p.Slug + "  " + p.Name }, func(p api.Project) string { return p.Slug }); err != nil {
			return api.Project{}, err
		}
	}
	var p api.Project
	if err := c.Get(a.Ctx, api.Path("projects", pid), nil, &p); err != nil {
		return p, err
	}
	return p, nil
}

func chooseEnvironment(a *app.App, c *api.Client, pid string) (api.Environment, error) {
	envs, err := api.ListAll[api.Environment](a.Ctx, c, api.Path("projects", pid, "environments"), nil)
	if err != nil {
		return api.Environment{}, err
	}
	v := a.T.Environment
	if v == "" {
		v = a.Getenv("LENVPS_ENVIRONMENT")
	}
	for _, e := range envs {
		if (v == "" && e.IsProduction) || (v != "" && (e.ID == v || e.Slug == v)) {
			return e, nil
		}
	}
	if v == "" {
		return api.Environment{}, errors.New("project chưa có môi trường production: thêm --environment")
	}
	return api.Environment{}, fmt.Errorf("không có môi trường %q trong project", v)
}

// chooseService: --service, hoặc hỏi chọn (được bỏ qua). Không có terminal thì không chọn.
func chooseService(a *app.App, c *api.Client, pid string) (*api.Service, error) {
	svcs, err := api.ListAll[api.Service](a.Ctx, c, api.Path("projects", pid, "services"), nil)
	if err != nil {
		return nil, err
	}
	v := a.T.Service
	if v == "" {
		v = a.Getenv("LENVPS_SERVICE")
	}
	if v == "" {
		if len(svcs) == 0 || !a.Interactive() {
			return nil, nil
		}
		opts := []string{"(không chọn service)"}
		for _, s := range svcs {
			opts = append(opts, output.S(s.Slug))
		}
		i, err := a.Choose("Chọn service mặc định", opts)
		if err != nil || i == 0 {
			return nil, err
		}
		return &svcs[i-1], nil
	}
	for i, s := range svcs {
		if s.ID == v || s.Slug == v {
			return &svcs[i], nil
		}
	}
	return nil, fmt.Errorf("không có service %q trong project", v)
}

// pickBySlug tìm theo slug, hoặc hỏi chọn khi v rỗng.
func pickBySlug[T any](a *app.App, q, v string, items []T, label func(T) (string, string), slug func(T) string) (string, error) {
	if v != "" {
		for _, it := range items {
			if slug(it) == v {
				id, _ := label(it)
				return id, nil
			}
		}
		return "", fmt.Errorf("không tìm thấy %q", v)
	}
	if len(items) == 0 {
		return "", errors.New("workspace chưa có project nào: tạo bằng `lenvps init <tên>`")
	}
	opts := make([]string, len(items))
	for i, it := range items {
		_, l := label(it)
		opts[i] = output.S(l)
	}
	i, err := a.Choose(q, opts)
	if err != nil {
		return "", err
	}
	id, _ := label(items[i])
	return id, nil
}

func unlinkCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "unlink",
		Short: "Bỏ gắn thư mục hiện tại (xoá .lenvps/project.json)",
		RunE: func(*cobra.Command, []string) error {
			_, dir, err := a.Link()
			if errors.Is(err, linkfile.ErrNotLinked) {
				return a.Output(map[string]bool{"unlinked": false}, func() { a.P.Println("Thư mục này chưa gắn với project nào.") })
			}
			if err != nil {
				return err
			}
			if err := linkfile.Remove(dir); err != nil {
				return err
			}
			return a.Output(map[string]any{"unlinked": true, "dir": dir}, func() { a.P.Printf("Đã bỏ gắn %s.\n", dir) })
		},
	}
}
