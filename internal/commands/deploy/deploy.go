// Package deploy: deploy, chạy lại, quay về bản trước, huỷ, xem lịch sử.
package deploy

import (
	"errors"
	"fmt"
	"time"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/lenvps/cli/internal/output"
	"github.com/lenvps/cli/internal/validate"
	"github.com/spf13/cobra"
)

// pollEvery: nhịp hỏi trạng thái khi --wait.
const pollEvery = 3 * time.Second

// Commands trả deploy, redeploy, rollback, cancel, deployments.
func Commands(a *app.App) []*cobra.Command {
	return []*cobra.Command{deployCmd(a), redeployCmd(a), rollbackCmd(a), cancelCmd(a), deploymentsCmd(a)}
}

// waitFlags: --wait và --timeout dùng chung.
type waitFlags struct {
	wait    bool
	timeout time.Duration
	// buildLog: in log build trong lúc chờ. Chỉ `deploy` bật: bản rollback dùng lại build cũ.
	buildLog bool
}

func (w *waitFlags) register(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&w.wait, "wait", false, "Chờ tới khi deploy xong; thoát mã khác 0 nếu hỏng (dùng trong CI)")
	cmd.Flags().DurationVar(&w.timeout, "timeout", 30*time.Minute, "Thời gian chờ tối đa khi --wait")
}

func deployCmd(a *app.App) *cobra.Command {
	var commit string
	var w waitFlags
	cmd := &cobra.Command{
		Use:   "deploy",
		Short: "Build và deploy đầu nhánh của môi trường, hoặc một commit",
		Example: "  lenvps deploy --wait\n" +
			"  lenvps deploy --commit $(git rev-parse HEAD) --wait",
		RunE: func(*cobra.Command, []string) error {
			if commit != "" {
				if err := validate.Commit(commit); err != nil {
					return cmdutil.Usagef("--commit: %v", err)
				}
			}
			t, err := a.Resolve(true)
			if err != nil {
				return err
			}
			c, _ := a.Client()
			var d api.Deployment
			body := map[string]string{"environment_id": t.EnvironmentID, "commit": commit}
			if err := c.Post(a.Ctx, api.Path("services", t.ServiceID, "deployments"), body, &d); err != nil {
				return err
			}
			return finish(a, c, d, w)
		},
	}
	cmd.Flags().StringVar(&commit, "commit", "", "Mã commit đầy đủ 40 ký tự (mặc định: đầu nhánh của môi trường)")
	w.register(cmd)
	w.buildLog = true
	a.AddTargetFlags(cmd, app.FlagProject|app.FlagEnvironment|app.FlagService)
	return cmd
}

// finish in deployment vừa tạo, và chờ nếu có --wait.
func finish(a *app.App, c *api.Client, d api.Deployment, w waitFlags) error {
	if !w.wait {
		return a.Output(d, func() {
			a.P.Printf("Deployment %s đã vào hàng đợi (%s).\n", output.S(d.ID), output.S(cmdutil.Status(d.Status)))
			a.P.Println("Theo dõi: lenvps deployments, hoặc chạy lại kèm --wait để chờ tới khi xong.")
		})
	}
	a.P.Notef("Deployment %s: %s", output.S(d.ID), output.S(cmdutil.Status(d.Status)))
	deadline := time.Now().Add(w.timeout)
	if w.buildLog {
		if err := followBuildLog(a, c, d.ID, deadline); err != nil {
			return err
		}
	}
	final, err := Wait(a, c, d, deadline)
	if err != nil {
		return err
	}
	if a.JSON {
		if err := a.P.PrintJSON(final); err != nil {
			return err
		}
	} else {
		a.P.Printf("Deployment %s: %s\n", output.S(final.ID), output.S(cmdutil.Status(final.Status)))
	}
	if final.Status != "active" {
		return fmt.Errorf("deployment kết thúc ở trạng thái %s", output.S(cmdutil.Status(final.Status)))
	}
	return nil
}

// Wait hỏi trạng thái cho tới khi deployment dừng hẳn hoặc quá deadline, in mỗi lần đổi trạng
// thái ra stderr.
func Wait(a *app.App, c *api.Client, d api.Deployment, deadline time.Time) (api.Deployment, error) {
	last := d.Status
	for !d.Finished() {
		if time.Now().After(deadline) {
			return d, errors.New("hết thời gian chờ; deployment vẫn tiếp tục trên máy chủ (xem `lenvps deployments`)")
		}
		if err := a.Sleep(a.Ctx, pollEvery); err != nil {
			return d, err
		}
		if err := c.Get(a.Ctx, api.Path("deployments", d.ID), nil, &d); err != nil {
			return d, err
		}
		if d.Status != last {
			a.P.Notef("… %s", output.S(cmdutil.Status(d.Status)))
			last = d.Status
		}
	}
	return d, nil
}
