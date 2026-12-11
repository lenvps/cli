// Package project: tạo project, liệt kê, gắn thư mục (link), trạng thái, mở trên web.
package project

import (
	"strings"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/lenvps/cli/internal/linkfile"
	"github.com/lenvps/cli/internal/output"
	"github.com/lenvps/cli/internal/validate"
	"github.com/spf13/cobra"
)

// Commands trả init, list, link, unlink, status, open.
func Commands(a *app.App) []*cobra.Command {
	return []*cobra.Command{initCmd(a), listCmd(a), linkCmd(a), unlinkCmd(a), statusCmd(a), openCmd(a)}
}

func initCmd(a *app.App) *cobra.Command {
	var slug string
	var noLink bool
	cmd := &cobra.Command{
		Use:   "init <tên>",
		Short: "Tạo project mới (kèm môi trường production) và gắn với thư mục hiện tại",
		Args:  cmdutil.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			name, err := validate.DisplayName(args[0])
			if err != nil {
				return cmdutil.Usagef("%v", err)
			}
			if slug == "" {
				slug = Slugify(name)
			}
			if err := validate.Slug(slug); err != nil {
				return cmdutil.Usagef("%v; đặt slug bằng --slug", err)
			}
			return runInit(a, name, slug, !noLink)
		},
	}
	cmd.Flags().StringVar(&slug, "slug", "", "Slug của project (mặc định sinh từ tên)")
	cmd.Flags().BoolVar(&noLink, "no-link", false, "Không gắn thư mục hiện tại với project mới")
	a.AddTargetFlags(cmd, app.FlagWorkspace)
	return cmd
}

type initResult struct {
	Project     api.Project      `json:"project"`
	Environment *api.Environment `json:"environment,omitempty"`
	LinkedDir   string           `json:"linked_dir,omitempty"`
}

func runInit(a *app.App, name, slug string, link bool) error {
	c, err := a.Client()
	if err != nil {
		return err
	}
	wid, err := a.WorkspaceID()
	if err != nil {
		return err
	}
	var p api.Project
	if err := c.Post(a.Ctx, api.Path("workspaces", wid, "projects"), map[string]string{"slug": slug, "name": name}, &p); err != nil {
		return err
	}
	res := initResult{Project: p}
	if link {
		env, err := production(a, c, p.ID)
		if err != nil {
			return err
		}
		if _, err := writeLink(a, linkfile.Link{WorkspaceID: p.WorkspaceID, ProjectID: p.ID, EnvironmentID: env.ID}); err != nil {
			return err
		}
		res.Environment, res.LinkedDir = &env, a.Cwd
	}
	return a.Output(res, func() {
		a.P.Printf("Đã tạo project %s (%s).\n", output.S(p.Name), output.S(p.Slug))
		if res.LinkedDir != "" {
			a.P.Printf("Đã gắn %s với project này, môi trường production.\n", res.LinkedDir)
		}
		a.P.Printf("Tiếp theo: lenvps add --repo owner/tên  hoặc  lenvps add --image …@sha256:…\n")
	})
}

// production tìm môi trường production của project.
func production(a *app.App, c *api.Client, pid string) (api.Environment, error) {
	envs, err := api.ListAll[api.Environment](a.Ctx, c, api.Path("projects", pid, "environments"), nil)
	if err != nil {
		return api.Environment{}, err
	}
	for _, e := range envs {
		if e.IsProduction {
			return e, nil
		}
	}
	return api.Environment{}, cmdutil.Usagef("project chưa có môi trường production: thêm --environment")
}

func listCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls", "projects"},
		Short:   "Liệt kê project trong workspace",
		RunE: func(*cobra.Command, []string) error {
			c, err := a.Client()
			if err != nil {
				return err
			}
			wid, err := a.WorkspaceID()
			if err != nil {
				return err
			}
			ps, err := api.ListAll[api.Project](a.Ctx, c, api.Path("workspaces", wid, "projects"), nil)
			if err != nil {
				return err
			}
			linked := ""
			if l, _, err := a.Link(); err == nil {
				linked = l.ProjectID
			}
			return a.Output(api.List[api.Project]{Items: ps}, func() {
				if len(ps) == 0 {
					a.P.Println("Workspace chưa có project nào. Tạo bằng: lenvps init <tên>")
					return
				}
				rows := make([][]string, 0, len(ps))
				for _, p := range ps {
					mark := ""
					if p.ID == linked {
						mark = "*"
					}
					rows = append(rows, []string{mark, p.Slug, p.Name, p.ID})
				}
				a.P.Table([]string{"", "SLUG", "TÊN", "ID"}, rows)
			})
		},
	}
	a.AddTargetFlags(cmd, app.FlagWorkspace)
	return cmd
}

// vietFold: bỏ dấu tiếng Việt để sinh slug từ tên.
var vietFold = map[rune]string{}

func init() {
	for base, chars := range map[string]string{
		"a": "àáảãạăằắẳẵặâầấẩẫậ", "e": "èéẻẽẹêềếểễệ", "i": "ìíỉĩị",
		"o": "òóỏõọôồốổỗộơờớởỡợ", "u": "ùúủũụưừứửữự", "y": "ỳýỷỹỵ", "d": "đ",
	} {
		for _, r := range chars {
			vietFold[r] = base
		}
	}
}

// Slugify sinh slug từ tên: bỏ dấu, chữ thường, ký tự khác thành dấu gạch.
func Slugify(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if s, ok := vietFold[r]; ok {
			b.WriteString(s)
			dash = false
			continue
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 31 {
		s = strings.TrimRight(s[:31], "-")
	}
	return s
}
