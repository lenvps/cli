package commands

import (
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/spf13/cobra"
)

// usageTemplate là bản tiếng Việt của mẫu mặc định trong cobra.
const usageTemplate = `Cách dùng:{{if .Runnable}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} <lệnh>{{end}}{{if gt (len .Aliases) 0}}

Tên khác:
  {{.NameAndAliases}}{{end}}{{if .HasExample}}

Ví dụ:
{{.Example}}{{end}}{{if .HasAvailableSubCommands}}{{$cmds := .Commands}}{{if eq (len .Groups) 0}}

Lệnh:{{range $cmds}}{{if (or .IsAvailableCommand (eq .Name "help"))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{else}}{{range $group := .Groups}}

{{.Title}}{{range $cmds}}{{if (and (eq .GroupID $group.ID) (or .IsAvailableCommand (eq .Name "help")))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{end}}{{if not .AllChildCommandsHaveGroup}}

Lệnh khác:{{range $cmds}}{{if (and (eq .GroupID "") (or .IsAvailableCommand (eq .Name "help")))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

Cờ:
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableInheritedFlags}}

Cờ chung:
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableSubCommands}}

Xem chi tiết một lệnh: {{.CommandPath}} <lệnh> --help{{end}}
`

const helpTemplate = `{{with (or .Long .Short)}}{{. | trimTrailingWhitespaces}}

{{end}}{{if or .Runnable .HasSubCommands}}{{.UsageString}}{{end}}`

// applyHelp đặt mẫu tiếng Việt cho mọi lệnh và bỏ chữ "[flags]" tiếng Anh ở dòng cách dùng.
func applyHelp(c *cobra.Command) {
	c.SetUsageTemplate(usageTemplate)
	c.SetHelpTemplate(helpTemplate)
	c.DisableFlagsInUseLine = true
	switch {
	case !c.HasParent():
		// Lệnh gốc: để cobra báo "unknown command", errors.go dịch lại.
	case c.HasSubCommands() && c.Args == nil:
		// Nhóm lệnh: gõ sai lệnh con thì báo lỗi (mã 2), không lặng lẽ in trợ giúp rồi thoát 0.
		c.Args = func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return cmdutil.Usagef("lệnh con không tồn tại: %s (xem `%s --help`)", args[0], cmd.CommandPath())
			}
			return nil
		}
		if !c.Runnable() {
			c.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
		}
	case c.Args == nil:
		c.Args = cmdutil.NoArgs
	}
	for _, sub := range c.Commands() {
		applyHelp(sub)
	}
}

func helpCommand(root *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use:   "help [lệnh]",
		Short: "Xem hướng dẫn của một lệnh",
		RunE: func(c *cobra.Command, args []string) error {
			cmd, _, err := root.Find(args)
			if cmd == nil || err != nil {
				return cmdutil.Usagef("lệnh không tồn tại: %v", args)
			}
			return cmd.Help()
		},
	}
}
