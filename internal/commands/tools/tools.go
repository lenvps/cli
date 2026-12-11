// Package tools: version, doctor, upgrade, completion.
package tools

import (
	"runtime"

	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/buildinfo"
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/spf13/cobra"
)

// Tolerant: annotation cho lệnh vẫn chạy khi cấu hình (địa chỉ API…) sai.
const Tolerant = "lenvps/tolerant"

var tolerant = map[string]string{Tolerant: "1"}

// Commands trả các lệnh tiện ích. root cần cho completion.
func Commands(a *app.App, root *cobra.Command) []*cobra.Command {
	return []*cobra.Command{versionCmd(a), doctorCmd(a), upgradeCmd(a), completionCmd(root)}
}

type versionInfo struct {
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	Go      string `json:"go"`
}

func versionCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:         "version",
		Short:       "Phiên bản CLI",
		Annotations: tolerant,
		RunE: func(*cobra.Command, []string) error {
			v := versionInfo{Version: buildinfo.Version, Commit: buildinfo.Commit, OS: runtime.GOOS, Arch: runtime.GOARCH, Go: runtime.Version()}
			return a.Output(v, func() {
				a.Printer().Printf("lenvps %s (%s/%s, %s)", v.Version, v.OS, v.Arch, v.Go)
				if v.Commit != "" {
					a.Printer().Printf(", commit %s", cmdutil.Short(v.Commit, 12))
				}
				a.Printer().Println()
			})
		},
	}
}

func completionCmd(root *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use:         "completion <bash|zsh|fish|powershell>",
		Short:       "In script gợi ý lệnh cho shell",
		Annotations: tolerant,
		Example: "  lenvps completion zsh > \"${fpath[1]}/_lenvps\"\n" +
			"  lenvps completion bash > /etc/bash_completion.d/lenvps\n" +
			"  lenvps completion fish > ~/.config/fish/completions/lenvps.fish\n" +
			"  lenvps completion powershell | Out-String | Invoke-Expression",
		ValidArgs: []string{"bash", "zsh", "fish", "powershell"},
		Args:      cmdutil.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			switch args[0] {
			case "bash":
				return root.GenBashCompletionV2(out, true)
			case "zsh":
				return root.GenZshCompletion(out)
			case "fish":
				return root.GenFishCompletion(out, true)
			case "powershell":
				return root.GenPowerShellCompletionWithDesc(out)
			}
			return cmdutil.Usagef("shell không hỗ trợ: chọn bash, zsh, fish hoặc powershell")
		},
	}
}
