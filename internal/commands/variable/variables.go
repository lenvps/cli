// Package variable: biến môi trường của service. Danh sách chỉ có tên; giá trị chỉ in khi
// có --values (gọi reveal, cần quyền admin và được ghi kiểm toán).
package variable

import (
	"fmt"
	"io"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"time"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/lenvps/cli/internal/output"
	"github.com/spf13/cobra"
)

// Command trả `variables` (mặc định liệt kê tên) với set, delete, import.
func Command(a *app.App) *cobra.Command {
	var values bool
	cmd := &cobra.Command{
		Use:     "variables",
		Aliases: []string{"vars", "variable", "var"},
		Short:   "Biến của service: list (chỉ tên), set, delete, import",
		Long: "Biến môi trường của service ở một môi trường.\n\n" +
			"Mặc định chỉ in tên biến. --values in cả giá trị: cần vai trò admin, có thể phải đăng nhập Google lại trên web, và mỗi lần xem được ghi kiểm toán.",
		RunE: func(*cobra.Command, []string) error { return runList(a, values) },
	}
	cmd.Flags().BoolVar(&values, "values", false, "In cả giá trị (bí mật!)")
	list := &cobra.Command{Use: "list", Aliases: []string{"ls"}, Short: "Liệt kê tên biến",
		RunE: func(*cobra.Command, []string) error { return runList(a, values) }}
	list.Flags().BoolVar(&values, "values", false, "In cả giá trị (bí mật!)")
	subs := []*cobra.Command{list, setCmd(a), deleteCmd(a), importCmd(a)}
	for _, c := range append(subs, cmd) {
		a.AddTargetFlags(c, app.FlagProject|app.FlagEnvironment|app.FlagService)
	}
	cmd.AddCommand(subs...)
	return cmd
}

type listResult struct {
	Items  []api.Variable    `json:"items"`
	Values map[string]string `json:"values,omitempty"`
}

func runList(a *app.App, values bool) error {
	t, err := a.Resolve(true)
	if err != nil {
		return err
	}
	c, _ := a.Client()
	vars, err := api.ListAll[api.Variable](a.Ctx, c, api.Path("services", t.ServiceID, "variables"), url.Values{"environment_id": {t.EnvironmentID}})
	if err != nil {
		return err
	}
	sort.Slice(vars, func(i, j int) bool { return vars[i].Key < vars[j].Key })
	res := listResult{Items: vars}
	if values && len(vars) > 0 {
		if res.Values, err = reveal(a, c, t, vars); err != nil {
			return err
		}
	}
	return a.Output(res, func() { printList(a, res, values) })
}

// reveal xin giá trị từng nhóm 100 key. Ghi giá trị ra file hay pipe phải có --yes.
func reveal(a *app.App, c *api.Client, t app.Target, vars []api.Variable) (map[string]string, error) {
	if !a.P.OutTTY {
		if err := a.Confirm("Sắp ghi giá trị bí mật ra file hoặc pipe (không phải terminal)"); err != nil {
			return nil, err
		}
	}
	a.P.Warnf("đang in GIÁ TRỊ BÍ MẬT. Mỗi lần xem được ghi vào nhật ký kiểm toán của workspace. Cẩn thận khi chia sẻ màn hình hay log CI.")
	out := map[string]string{}
	for start := 0; start < len(vars); start += 100 {
		end := min(start+100, len(vars))
		keys := make([]string, 0, end-start)
		for _, v := range vars[start:end] {
			keys = append(keys, v.Key)
		}
		var r struct {
			Values map[string]string `json:"values"`
		}
		body := map[string]any{"environment_id": t.EnvironmentID, "keys": keys}
		if err := c.Post(a.Ctx, api.Path("services", t.ServiceID, "variables", "reveal"), body, &r); err != nil {
			return nil, err
		}
		for k, v := range r.Values {
			out[k] = v
		}
	}
	return out, nil
}

// safeValue: giá trị chỉ gồm các ký tự này thì in nguyên; ngược lại in dạng có ngoặc kép và
// escape kiểu Go, để ký tự điều khiển hay xuống dòng không chạm tới terminal.
var safeValue = regexp.MustCompile(`^[A-Za-z0-9_./:@%+=,~-]*$`)

func raw(a *app.App) io.Writer {
	if a.P.Raw != nil {
		return a.P.Raw
	}
	return a.P.Out
}

func printList(a *app.App, res listResult, values bool) {
	if len(res.Items) == 0 {
		a.P.Println("Service chưa có biến nào ở môi trường này. Đặt bằng: lenvps variables set KEY")
		return
	}
	if values {
		for _, v := range res.Items {
			val := res.Values[v.Key]
			if !safeValue.MatchString(val) {
				val = strconv.Quote(val)
			}
			// Giá trị đã an toàn (chỉ ký tự cho phép, hoặc đã Quote): in thẳng để không bị cắt.
			fmt.Fprintf(raw(a), "%s=%s\n", output.S(v.Key), val)
		}
		return
	}
	now := time.Now()
	rows := make([][]string, 0, len(res.Items))
	for _, v := range res.Items {
		rows = append(rows, []string{v.Key, cmdutil.Ago(v.UpdatedAt, now), v.UpdatedBy})
	}
	a.P.Table([]string{"TÊN", "SỬA LÚC", "NGƯỜI SỬA"}, rows)
	a.P.Println("\nChỉ in tên biến. Xem giá trị: lenvps variables --values (cần quyền admin, được ghi kiểm toán).")
}
