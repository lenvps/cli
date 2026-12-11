package project

import (
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/apiurl"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/browser"
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/lenvps/cli/internal/output"
	"github.com/lenvps/cli/internal/validate"
	"github.com/spf13/cobra"
)

func statusCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Trạng thái từng service: bản đang chạy, commit, domain",
		RunE:  func(*cobra.Command, []string) error { return runStatus(a) },
	}
	a.AddTargetFlags(cmd, app.FlagProject|app.FlagEnvironment)
	return cmd
}

type serviceStatus struct {
	Service    api.Service     `json:"service"`
	Deployment *api.Deployment `json:"latest_deployment"`
	Domains    []api.Domain    `json:"domains"`
}

type statusResult struct {
	Project     api.Project     `json:"project"`
	Environment api.Environment `json:"environment"`
	Services    []serviceStatus `json:"services"`
}

func runStatus(a *app.App) error {
	t, err := a.Resolve(false)
	if err != nil {
		return err
	}
	c, _ := a.Client()
	var res statusResult
	if err := c.Get(a.Ctx, api.Path("projects", t.ProjectID), nil, &res.Project); err != nil {
		return err
	}
	envs, err := api.ListAll[api.Environment](a.Ctx, c, api.Path("projects", t.ProjectID, "environments"), nil)
	if err != nil {
		return err
	}
	for _, e := range envs {
		if e.ID == t.EnvironmentID {
			res.Environment = e
		}
	}
	svcs, err := api.ListAll[api.Service](a.Ctx, c, api.Path("projects", t.ProjectID, "services"), nil)
	if err != nil {
		return err
	}
	for _, s := range svcs {
		st, err := serviceState(a, c, s, t.EnvironmentID)
		if err != nil {
			return err
		}
		res.Services = append(res.Services, st)
	}
	return a.Output(res, func() { printStatus(a, res) })
}

func serviceState(a *app.App, c *api.Client, s api.Service, eid string) (serviceStatus, error) {
	q := url.Values{"environment_id": {eid}}
	st := serviceStatus{Service: s, Domains: []api.Domain{}}
	var deps api.List[api.Deployment]
	q.Set("limit", "20")
	if err := c.Get(a.Ctx, api.Path("services", s.ID, "deployments"), q, &deps); err != nil {
		return st, err
	}
	st.Deployment = Latest(deps.Items)
	doms, err := api.ListAll[api.Domain](a.Ctx, c, api.Path("services", s.ID, "domains"), url.Values{"environment_id": {eid}})
	if err != nil {
		return st, err
	}
	st.Domains = doms
	return st, nil
}

// Latest chọn deployment mới nhất theo created_at (API chưa hứa thứ tự sắp xếp).
func Latest(ds []api.Deployment) *api.Deployment {
	var best *api.Deployment
	for i := range ds {
		if best == nil || ds[i].CreatedAt.After(best.CreatedAt) {
			best = &ds[i]
		}
	}
	return best
}

func printStatus(a *app.App, res statusResult) {
	a.P.Printf("Project %s (%s) · môi trường %s · nhánh %s\n\n", output.S(res.Project.Name), output.S(res.Project.Slug),
		output.S(res.Environment.Slug), output.S(res.Environment.Branch))
	if len(res.Services) == 0 {
		a.P.Println("Chưa có service nào. Thêm bằng: lenvps add --repo owner/tên")
		return
	}
	now := time.Now()
	rows := make([][]string, 0, len(res.Services))
	for _, s := range res.Services {
		st, commit, when := "chưa deploy", "", ""
		if d := s.Deployment; d != nil {
			st, commit, when = cmdutil.Status(d.Status), cmdutil.Short(d.Commit, 8), cmdutil.Ago(d.CreatedAt, now)
		}
		hosts := make([]string, 0, len(s.Domains))
		for _, d := range s.Domains {
			hosts = append(hosts, d.Hostname)
		}
		rows = append(rows, []string{s.Service.Slug, st, output.Dash(commit), output.Dash(when), output.Dash(strings.Join(hosts, ", "))})
	}
	a.P.Table([]string{"SERVICE", "TRẠNG THÁI", "COMMIT", "LÚC", "DOMAIN"}, rows)
}

func openCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "open",
		Short: "Mở trang project (hoặc trang service với --service) trên trình duyệt",
		RunE:  func(*cobra.Command, []string) error { return runOpen(a) },
	}
	a.AddTargetFlags(cmd, app.FlagProject|app.FlagEnvironment|app.FlagService)
	return cmd
}

func runOpen(a *app.App) error {
	// Chỉ mở trang service khi người dùng chọn rõ (--service hoặc LENVPS_SERVICE).
	withService := strings.TrimSpace(a.T.Service) != "" || strings.TrimSpace(a.Getenv("LENVPS_SERVICE")) != ""
	t, err := a.Resolve(withService)
	if err != nil {
		return err
	}
	if !withService {
		t.ServiceID = ""
	}
	u, err := dashboardURL(a, t)
	if err != nil {
		return err
	}
	// Chỉ mở link https (hoặc localhost khi dev), không bao giờ mở scheme khác.
	if err := browser.Check(u); err != nil {
		return err
	}
	return a.Output(map[string]string{"url": u}, func() {
		a.P.Println(u)
		if err := a.OpenBrowser(u); err != nil {
			a.P.Notef("(Không mở được trình duyệt; hãy tự mở link trên.)")
		}
	})
}

// dashboardURL: route của web-client, /w/{workspace}/p/{project}[/s/{service}]?env={environment}.
// workspace_id lấy từ máy chủ: --project dạng UUID không kèm workspace, file link thì có thể đã cũ.
func dashboardURL(a *app.App, t app.Target) (string, error) {
	c, err := a.Client()
	if err != nil {
		return "", err
	}
	var p api.Project
	if err := c.Get(a.Ctx, api.Path("projects", t.ProjectID), nil, &p); err != nil {
		return "", err
	}
	for _, id := range []string{p.WorkspaceID, t.ProjectID, t.EnvironmentID} {
		if !validate.UUID(id) {
			return "", errors.New("máy chủ hoặc file link chứa ID sai định dạng: không mở")
		}
	}
	path := "/w/" + p.WorkspaceID + "/p/" + t.ProjectID
	if t.ServiceID != "" {
		if !validate.UUID(t.ServiceID) {
			return "", errors.New("ID service sai định dạng: không mở")
		}
		path += "/s/" + t.ServiceID
	}
	return apiurl.Origin(a.Base()) + path + "?env=" + url.QueryEscape(t.EnvironmentID), nil
}
