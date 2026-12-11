package domain

import (
	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/output"
	"github.com/spf13/cobra"
)

func tcpCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tcp",
		Short: "Bật, tắt cổng TCP công khai của service (database…)",
	}
	enable := &cobra.Command{Use: "enable", Short: "Mở cổng TCP ra Internet (cần đăng nhập Google lại trên web)",
		RunE: func(*cobra.Command, []string) error { return runTCP(a, true) }}
	disable := &cobra.Command{Use: "disable", Short: "Đóng cổng TCP",
		RunE: func(*cobra.Command, []string) error { return runTCP(a, false) }}
	for _, c := range []*cobra.Command{enable, disable} {
		a.AddTargetFlags(c, app.FlagProject|app.FlagEnvironment|app.FlagService)
	}
	cmd.AddCommand(enable, disable)
	return cmd
}

func runTCP(a *app.App, enabled bool) error {
	t, err := a.Resolve(true)
	if err != nil {
		return err
	}
	if enabled {
		if err := a.Confirm("Mở cổng TCP ra Internet? Ai biết địa chỉ cũng kết nối được: chỉ bật khi app có mật khẩu mạnh."); err != nil {
			return err
		}
	}
	c, _ := a.Client()
	var res api.TCP
	body := map[string]any{"environment_id": t.EnvironmentID, "enabled": enabled}
	if err := c.Put(a.Ctx, api.Path("services", t.ServiceID, "tcp"), body, &res); err != nil {
		return err
	}
	return a.Output(res, func() {
		if res.Enabled {
			a.P.Printf("Đã mở cổng TCP: %s:%d\n", output.S(res.Host), res.Port)
			return
		}
		a.P.Println("Đã đóng cổng TCP.")
	})
}
