// Package commands dựng cây lệnh `lenvps` bằng cobra và chạy nó.
package commands

import (
	"context"
	"io"

	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/commands/auth"
	"github.com/lenvps/cli/internal/commands/deploy"
	"github.com/lenvps/cli/internal/commands/domain"
	"github.com/lenvps/cli/internal/commands/environment"
	"github.com/lenvps/cli/internal/commands/logs"
	"github.com/lenvps/cli/internal/commands/pending"
	"github.com/lenvps/cli/internal/commands/project"
	"github.com/lenvps/cli/internal/commands/service"
	"github.com/lenvps/cli/internal/commands/tools"
	"github.com/lenvps/cli/internal/commands/variable"
	"github.com/lenvps/cli/internal/commands/workspace"
	"github.com/spf13/cobra"
)

// Nhóm lệnh trong trang trợ giúp.
const (
	groupAccount = "account"
	groupProject = "project"
	groupService = "service"
	groupDeploy  = "deploy"
	groupNetwork = "network"
	groupTools   = "tools"
	groupLater   = "later"
)

// NewRoot dựng lệnh gốc với mọi lệnh con.
func NewRoot(a *app.App) *cobra.Command {
	root := &cobra.Command{
		Use:   "lenvps",
		Short: "Dòng lệnh của LenVPS: deploy, biến, domain từ terminal hay CI",
		Long: "lenvps — dòng lệnh của LenVPS.\n\n" +
			"Đăng nhập: lenvps login. Trong CI: đặt LENVPS_TOKEN (token project lvp_… tạo trên web).",
		SilenceErrors: true,
		SilenceUsage:  true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			err := a.Init()
			if err != nil && cmd.Annotations[tools.Tolerant] == "1" {
				a.InitErr = err
				return nil
			}
			return err
		},
	}
	pf := root.PersistentFlags()
	pf.BoolVar(&a.JSON, "json", false, "In kết quả dạng JSON (cho script)")
	pf.StringVar(&a.APIURL, "api-url", "", "Địa chỉ API (mặc định https://app.lenvps.com; hoặc biến LENVPS_API_URL)")
	pf.BoolVarP(&a.Yes, "yes", "y", false, "Không hỏi xác nhận (dùng trong script)")
	pf.BoolP("help", "h", false, "Xem hướng dẫn")

	root.AddGroup(
		&cobra.Group{ID: groupAccount, Title: "Tài khoản:"},
		&cobra.Group{ID: groupProject, Title: "Project:"},
		&cobra.Group{ID: groupService, Title: "Service và biến:"},
		&cobra.Group{ID: groupDeploy, Title: "Deploy:"},
		&cobra.Group{ID: groupNetwork, Title: "Mạng:"},
		&cobra.Group{ID: groupTools, Title: "Tiện ích:"},
		&cobra.Group{ID: groupLater, Title: "Chưa hỗ trợ (API chưa có):"},
	)
	add(root, groupAccount, auth.Commands(a)...)
	add(root, groupAccount, workspace.Command(a))
	add(root, groupProject, project.Commands(a)...)
	add(root, groupProject, environment.Command(a))
	add(root, groupService, service.Commands(a)...)
	add(root, groupService, variable.Command(a))
	add(root, groupDeploy, deploy.Commands(a)...)
	add(root, groupDeploy, logs.Command(a))
	add(root, groupNetwork, domain.Commands(a)...)
	add(root, groupTools, tools.Commands(a, root)...)
	add(root, groupLater, pending.Commands(a)...)

	root.CompletionOptions.DisableDefaultCmd = true
	root.SetHelpCommand(helpCommand(root))
	root.SetHelpCommandGroupID(groupTools)
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(translateFlagError(err)) })
	applyHelp(root)
	return root
}

func add(root *cobra.Command, group string, cmds ...*cobra.Command) {
	for _, c := range cmds {
		c.GroupID = group
		root.AddCommand(c)
	}
}

// Run chạy CLI với args và trả mã thoát.
func Run(ctx context.Context, args []string, in io.Reader, stdout, stderr io.Writer) int {
	a := app.New(ctx, in, stdout, stderr)
	return Execute(a, args)
}

// Execute chạy cây lệnh trên một App đã dựng sẵn (test dùng để thay vào/ra).
func Execute(a *app.App, args []string) int {
	root := NewRoot(a)
	root.SetArgs(args)
	root.SetIn(a.In)
	root.SetOut(a.Stdout)
	root.SetErr(a.Stderr)
	err := root.ExecuteContext(a.Ctx)
	if err == nil {
		return 0
	}
	return reportError(a, err)
}
