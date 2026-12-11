package deploy

import (
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/lenvps/cli/internal/output"
	"github.com/spf13/cobra"
)

// history đọc tối đa limit deployment của service ở môi trường, mới nhất trước.
func history(a *app.App, t app.Target, limit int) ([]api.Deployment, error) {
	c, _ := a.Client()
	q := url.Values{"environment_id": {t.EnvironmentID}, "limit": {strconv.Itoa(limit)}}
	var l api.List[api.Deployment]
	if err := c.Get(a.Ctx, api.Path("services", t.ServiceID, "deployments"), q, &l); err != nil {
		return nil, err
	}
	// API chưa hứa thứ tự: tự sắp mới nhất trước.
	sort.SliceStable(l.Items, func(i, j int) bool { return l.Items[i].CreatedAt.After(l.Items[j].CreatedAt) })
	return l.Items, nil
}

func deploymentsCmd(a *app.App) *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:     "deployments",
		Aliases: []string{"deployment", "ds"},
		Short:   "Lịch sử deploy của service",
		RunE: func(*cobra.Command, []string) error {
			if limit < 1 || limit > 100 {
				return cmdutil.Usagef("--limit phải từ 1 tới 100")
			}
			t, err := a.Resolve(true)
			if err != nil {
				return err
			}
			ds, err := history(a, t, limit)
			if err != nil {
				return err
			}
			return a.Output(api.List[api.Deployment]{Items: ds}, func() { printHistory(a, ds) })
		},
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 20, "Số deployment tối đa (1–100)")
	a.AddTargetFlags(cmd, app.FlagProject|app.FlagEnvironment|app.FlagService)
	return cmd
}

func printHistory(a *app.App, ds []api.Deployment) {
	if len(ds) == 0 {
		a.P.Println("Chưa có deployment nào. Deploy bằng: lenvps deploy")
		return
	}
	now := time.Now()
	rows := make([][]string, 0, len(ds))
	for _, d := range ds {
		rows = append(rows, []string{cmdutil.Short(d.ID, 8), cmdutil.Status(d.Status), output.Dash(cmdutil.Short(d.Commit, 8)), d.Trigger, cmdutil.Ago(d.CreatedAt, now)})
	}
	a.P.Table([]string{"ID", "TRẠNG THÁI", "COMMIT", "KÍCH HOẠT", "LÚC"}, rows)
}

// pick tìm deployment theo ID đầy đủ hoặc tiền tố (ít nhất 8 ký tự, như cột ID ở bảng).
func pick(ds []api.Deployment, ref string) (api.Deployment, error) {
	var hit []api.Deployment
	for _, d := range ds {
		if d.ID == ref || (len(ref) >= 8 && strings.HasPrefix(d.ID, ref)) {
			hit = append(hit, d)
		}
	}
	switch len(hit) {
	case 1:
		return hit[0], nil
	case 0:
		return api.Deployment{}, fmt.Errorf("không tìm thấy deployment %q trong 100 bản gần nhất", ref)
	}
	return api.Deployment{}, fmt.Errorf("%q trùng nhiều deployment: dùng ID đầy đủ", ref)
}

func redeployCmd(a *app.App) *cobra.Command {
	var w waitFlags
	cmd := &cobra.Command{
		Use:   "redeploy",
		Short: "Chạy lại bản đang chạy (cùng image, biến mới nhất)",
		RunE: func(*cobra.Command, []string) error {
			t, err := a.Resolve(true)
			if err != nil {
				return err
			}
			ds, err := history(a, t, 100)
			if err != nil {
				return err
			}
			for _, d := range ds {
				if d.Status == "active" {
					return action(a, d.ID, w)
				}
			}
			return errors.New("service chưa có bản nào đang chạy ở môi trường này: dùng `lenvps deploy`")
		},
	}
	w.register(cmd)
	a.AddTargetFlags(cmd, app.FlagProject|app.FlagEnvironment|app.FlagService)
	return cmd
}

// action gọi rollback trên một deployment: API dùng lệnh này cho cả "chạy lại image của bản X".
func action(a *app.App, id string, w waitFlags) error {
	c, _ := a.Client()
	var d api.Deployment
	if err := c.Post(a.Ctx, api.Path("deployments", id, "rollback"), nil, &d); err != nil {
		return err
	}
	return finish(a, c, d, w)
}

func rollbackCmd(a *app.App) *cobra.Command {
	var w waitFlags
	cmd := &cobra.Command{
		Use:   "rollback [ID]",
		Short: "Quay về bản trước (hoặc một deployment cụ thể)",
		Args:  cmdutil.RangeArgs(0, 1),
		RunE: func(_ *cobra.Command, args []string) error {
			t, err := a.Resolve(true)
			if err != nil {
				return err
			}
			ds, err := history(a, t, 100)
			if err != nil {
				return err
			}
			target, err := rollbackTarget(ds, args)
			if err != nil {
				return err
			}
			return action(a, target.ID, w)
		},
	}
	w.register(cmd)
	a.AddTargetFlags(cmd, app.FlagProject|app.FlagEnvironment|app.FlagService)
	return cmd
}

// rollbackTarget: có ID thì dùng ID; không thì bản gần nhất từng chạy (superseded) trước bản đang chạy.
func rollbackTarget(ds []api.Deployment, args []string) (api.Deployment, error) {
	if len(args) == 1 {
		return pick(ds, args[0])
	}
	seenActive := false
	for _, d := range ds {
		if d.Status == "active" {
			seenActive = true
			continue
		}
		if seenActive && d.Status == "superseded" {
			return d, nil
		}
	}
	return api.Deployment{}, errors.New("không có bản cũ nào để quay về (xem `lenvps deployments`)")
}

func cancelCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cancel [ID]",
		Short: "Huỷ deployment đang chờ hoặc đang chạy (mặc định: bản mới nhất)",
		Args:  cmdutil.RangeArgs(0, 1),
		RunE: func(_ *cobra.Command, args []string) error {
			t, err := a.Resolve(true)
			if err != nil {
				return err
			}
			ds, err := history(a, t, 100)
			if err != nil {
				return err
			}
			d, err := cancelTarget(ds, args)
			if err != nil {
				return err
			}
			c, _ := a.Client()
			if err := c.Post(a.Ctx, api.Path("deployments", d.ID, "cancel"), nil, nil); err != nil {
				return err
			}
			return a.Output(map[string]any{"canceled": true, "deployment_id": d.ID}, func() {
				a.P.Printf("Đã gửi lệnh huỷ deployment %s.\n", output.S(d.ID))
			})
		},
	}
	a.AddTargetFlags(cmd, app.FlagProject|app.FlagEnvironment|app.FlagService)
	return cmd
}

func cancelTarget(ds []api.Deployment, args []string) (api.Deployment, error) {
	if len(args) == 1 {
		return pick(ds, args[0])
	}
	for _, d := range ds {
		if d.Running() {
			return d, nil
		}
	}
	return api.Deployment{}, errors.New("không có deployment nào đang chờ hay đang chạy để huỷ")
}
