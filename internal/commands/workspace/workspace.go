// Package workspace: liệt kê và chọn workspace mặc định.
package workspace

import (
	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/lenvps/cli/internal/output"
	"github.com/lenvps/cli/internal/settings"
	"github.com/spf13/cobra"
)

// Command trả `workspace` với hai lệnh con list và use.
func Command(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "workspace",
		Aliases: []string{"workspaces", "ws"},
		Short:   "Liệt kê và chọn workspace",
	}
	cmd.AddCommand(listCmd(a), useCmd(a))
	return cmd
}

func listCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "Liệt kê workspace bạn là thành viên",
		RunE: func(*cobra.Command, []string) error {
			c, err := a.Client()
			if err != nil {
				return err
			}
			ws, err := api.ListAll[api.Workspace](a.Ctx, c, api.Path("workspaces"), nil)
			if err != nil {
				return err
			}
			current := ""
			if s, err := a.Settings(); err == nil {
				current = s.Hosts[a.Origin()].WorkspaceID
			}
			return a.Output(api.List[api.Workspace]{Items: ws}, func() { printList(a, ws, current) })
		},
	}
}

func printList(a *app.App, ws []api.Workspace, current string) {
	if len(ws) == 0 {
		a.P.Println("Bạn chưa là thành viên workspace nào.")
		return
	}
	rows := make([][]string, 0, len(ws))
	for _, w := range ws {
		mark := ""
		if w.ID == current {
			mark = "*"
		}
		rows = append(rows, []string{mark, w.Name, w.Role, cmdutil.Status(w.Status), w.ID})
	}
	a.P.Table([]string{"", "TÊN", "VAI TRÒ", "TRẠNG THÁI", "ID"}, rows)
}

func useCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "use <tên|ID>",
		Short: "Chọn workspace mặc định cho các lệnh không có file link",
		Args:  cmdutil.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			wid, err := a.FindWorkspace(args[0])
			if err != nil {
				return err
			}
			c, _ := a.Client()
			var w api.Workspace
			if err := c.Get(a.Ctx, api.Path("workspaces", wid), nil, &w); err != nil {
				return err
			}
			if err := cmdutil.CheckID(w.ID); err != nil {
				return err
			}
			s, err := a.Settings()
			if err != nil {
				return err
			}
			s.Hosts[a.Origin()] = settings.Host{WorkspaceID: w.ID}
			if err := s.Save(a.ConfigDir()); err != nil {
				return err
			}
			return a.Output(w, func() {
				a.P.Printf("Đã chọn workspace %s (%s).\n", output.S(w.Name), output.S(w.ID))
			})
		},
	}
}
