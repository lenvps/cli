package app

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/linkfile"
	"github.com/lenvps/cli/internal/validate"
	"github.com/spf13/cobra"
)

// TargetFlags là các cờ chọn workspace, project, môi trường, service (ID hoặc slug/tên).
type TargetFlags struct {
	Workspace, Project, Environment, Service string
}

// Target là kết quả đã xác định, chỉ gồm ID.
type Target struct {
	WorkspaceID   string `json:"workspace_id,omitempty"`
	ProjectID     string `json:"project_id"`
	EnvironmentID string `json:"environment_id"`
	ServiceID     string `json:"service_id,omitempty"`
	// LinkDir là thư mục chứa .lenvps nếu project lấy từ file link.
	LinkDir string `json:"-"`
}

// Cờ nào được thêm vào lệnh.
const (
	FlagWorkspace = 1 << iota
	FlagProject
	FlagEnvironment
	FlagService
)

// AddTargetFlags thêm cờ chọn đối tượng vào cmd.
func (a *App) AddTargetFlags(cmd *cobra.Command, which int) {
	f := cmd.Flags()
	if which&FlagWorkspace != 0 {
		f.StringVarP(&a.T.Workspace, "workspace", "w", "", "Workspace (ID hoặc tên); hoặc biến LENVPS_WORKSPACE")
	}
	if which&FlagProject != 0 {
		f.StringVarP(&a.T.Project, "project", "p", "", "Project (ID hoặc slug); hoặc biến LENVPS_PROJECT")
	}
	if which&FlagEnvironment != 0 {
		f.StringVarP(&a.T.Environment, "environment", "e", "", "Môi trường (ID hoặc slug); hoặc biến LENVPS_ENVIRONMENT")
	}
	if which&FlagService != 0 {
		f.StringVarP(&a.T.Service, "service", "s", "", "Service (ID hoặc slug); hoặc biến LENVPS_SERVICE")
	}
}

// pick: cờ, rồi biến môi trường.
func (a *App) pick(flag, env string) string {
	if v := strings.TrimSpace(flag); v != "" {
		return v
	}
	return strings.TrimSpace(a.Getenv(env))
}

// Link tìm file .lenvps/project.json từ thư mục hiện tại đi lên.
func (a *App) Link() (linkfile.Link, string, error) { return linkfile.Find(a.Cwd) }

// Resolve xác định project, môi trường và (nếu cần) service. Thứ tự: cờ, biến LENVPS_*, file
// link. Môi trường và service trong file link chỉ dùng khi project trùng project đã link.
func (a *App) Resolve(needService bool) (Target, error) {
	c, err := a.Client()
	if err != nil {
		return Target{}, err
	}
	link, dir, lerr := a.Link()
	if lerr != nil && !errors.Is(lerr, linkfile.ErrNotLinked) {
		return Target{}, lerr
	}
	t := Target{}
	pv := a.pick(a.T.Project, "LENVPS_PROJECT")
	switch {
	case pv != "":
		if t.ProjectID, t.WorkspaceID, err = a.projectID(c, pv); err != nil {
			return t, err
		}
	case lerr == nil:
		t.ProjectID, t.WorkspaceID, t.LinkDir = link.ProjectID, link.WorkspaceID, dir
	default:
		return t, linkfile.ErrNotLinked
	}
	sameProject := lerr == nil && link.ProjectID == t.ProjectID
	if t.EnvironmentID, err = a.environmentID(c, t.ProjectID, a.pick(a.T.Environment, "LENVPS_ENVIRONMENT"), sameProject, link); err != nil {
		return t, err
	}
	if !needService {
		if sameProject && a.pick(a.T.Service, "LENVPS_SERVICE") == "" {
			t.ServiceID = link.ServiceID
		}
		return t, nil
	}
	t.ServiceID, err = a.serviceID(c, t.ProjectID, a.pick(a.T.Service, "LENVPS_SERVICE"), sameProject, link)
	return t, err
}

func (a *App) projectID(c *api.Client, v string) (string, string, error) {
	if validate.UUID(v) {
		return v, "", nil
	}
	wid, err := a.WorkspaceID()
	if err != nil {
		return "", "", err
	}
	ps, err := api.ListAll[api.Project](a.Ctx, c, api.Path("workspaces", wid, "projects"), nil)
	if err != nil {
		return "", "", err
	}
	for _, p := range ps {
		if p.Slug == v {
			return p.ID, wid, nil
		}
	}
	return "", "", fmt.Errorf("không có project %q trong workspace đang chọn", v)
}

func (a *App) environmentID(c *api.Client, pid, v string, sameProject bool, link linkfile.Link) (string, error) {
	if validate.UUID(v) {
		return v, nil
	}
	if v == "" && sameProject {
		return link.EnvironmentID, nil
	}
	envs, err := api.ListAll[api.Environment](a.Ctx, c, api.Path("projects", pid, "environments"), nil)
	if err != nil {
		return "", err
	}
	for _, e := range envs {
		if (v == "" && e.IsProduction) || (v != "" && e.Slug == v) {
			return e.ID, nil
		}
	}
	if v == "" {
		return "", errors.New("project chưa có môi trường production: thêm --environment")
	}
	return "", fmt.Errorf("không có môi trường %q trong project", v)
}

func (a *App) serviceID(c *api.Client, pid, v string, sameProject bool, link linkfile.Link) (string, error) {
	if validate.UUID(v) {
		return v, nil
	}
	if v == "" && sameProject && link.ServiceID != "" {
		return link.ServiceID, nil
	}
	svcs, err := api.ListAll[api.Service](a.Ctx, c, api.Path("projects", pid, "services"), nil)
	if err != nil {
		return "", err
	}
	if v == "" {
		if len(svcs) == 1 {
			return svcs[0].ID, nil
		}
		return "", errors.New("chưa chọn service: thêm --service <slug> hoặc chạy `lenvps service use <slug>`")
	}
	for _, s := range svcs {
		if s.Slug == v {
			return s.ID, nil
		}
	}
	return "", fmt.Errorf("không có service %q trong project", v)
}

// WorkspaceID: cờ, biến LENVPS_WORKSPACE, file link, workspace đã chọn bằng `workspace use`,
// hoặc workspace duy nhất của tài khoản.
func (a *App) WorkspaceID() (string, error) {
	c, err := a.Client()
	if err != nil {
		return "", err
	}
	if v := a.pick(a.T.Workspace, "LENVPS_WORKSPACE"); v != "" {
		return a.FindWorkspace(v)
	}
	if l, _, err := a.Link(); err == nil {
		return l.WorkspaceID, nil
	}
	if s, err := a.Settings(); err == nil && s.Hosts[a.Origin()].WorkspaceID != "" {
		return s.Hosts[a.Origin()].WorkspaceID, nil
	}
	ws, err := api.ListAll[api.Workspace](a.Ctx, c, api.Path("workspaces"), nil)
	if err != nil {
		return "", err
	}
	if len(ws) == 1 {
		return ws[0].ID, nil
	}
	return "", errors.New("bạn có nhiều workspace: chọn bằng `lenvps workspace use <tên>` hoặc thêm --workspace")
}

// FindWorkspace nhận ID hoặc tên workspace (không phân biệt hoa thường).
func (a *App) FindWorkspace(v string) (string, error) {
	if validate.UUID(v) {
		return v, nil
	}
	c, err := a.Client()
	if err != nil {
		return "", err
	}
	ws, err := api.ListAll[api.Workspace](a.Ctx, c, api.Path("workspaces"), nil)
	if err != nil {
		return "", err
	}
	var hit []string
	for _, w := range ws {
		if strings.EqualFold(w.Name, v) {
			hit = append(hit, w.ID)
		}
	}
	switch len(hit) {
	case 1:
		return hit[0], nil
	case 0:
		return "", fmt.Errorf("không có workspace tên %q (xem `lenvps workspace list`)", v)
	}
	return "", fmt.Errorf("có %d workspace cùng tên %q: dùng ID", len(hit), v)
}
