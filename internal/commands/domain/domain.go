// Package domain: domain tự sinh và domain riêng của service, cổng TCP.
package domain

import (
	"fmt"
	"net/url"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/lenvps/cli/internal/output"
	"github.com/lenvps/cli/internal/validate"
	"github.com/spf13/cobra"
)

// Commands trả `domain` và `tcp`.
func Commands(a *app.App) []*cobra.Command {
	return []*cobra.Command{domainCmd(a), tcpCmd(a)}
}

func domainCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "domain",
		Aliases: []string{"domains"},
		Short:   "Domain của service: list, add, remove, verify",
		RunE:    func(*cobra.Command, []string) error { return runList(a) },
	}
	list := &cobra.Command{Use: "list", Aliases: []string{"ls"}, Short: "Liệt kê domain",
		RunE: func(*cobra.Command, []string) error { return runList(a) }}
	add := &cobra.Command{Use: "add <hostname>", Short: "Thêm domain riêng và in bản ghi DNS cần tạo", Args: cmdutil.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error { return runAdd(a, args[0]) }}
	remove := &cobra.Command{Use: "remove <hostname|ID>", Aliases: []string{"rm", "delete"}, Short: "Gỡ domain riêng", Args: cmdutil.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error { return runRemove(a, args[0]) }}
	verify := &cobra.Command{Use: "verify <hostname|ID>", Short: "Kiểm lại bản ghi TXT và CNAME ngay", Args: cmdutil.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error { return runVerify(a, args[0]) }}
	subs := []*cobra.Command{list, add, remove, verify}
	for _, c := range append(subs, cmd) {
		a.AddTargetFlags(c, app.FlagProject|app.FlagEnvironment|app.FlagService)
	}
	cmd.AddCommand(subs...)
	return cmd
}

func listDomains(a *app.App) (app.Target, []api.Domain, error) {
	t, err := a.Resolve(true)
	if err != nil {
		return t, nil, err
	}
	c, _ := a.Client()
	ds, err := api.ListAll[api.Domain](a.Ctx, c, api.Path("services", t.ServiceID, "domains"), url.Values{"environment_id": {t.EnvironmentID}})
	return t, ds, err
}

func runList(a *app.App) error {
	_, ds, err := listDomains(a)
	if err != nil {
		return err
	}
	return a.Output(api.List[api.Domain]{Items: ds}, func() {
		if len(ds) == 0 {
			a.P.Println("Service chưa có domain ở môi trường này.")
			return
		}
		rows := make([][]string, 0, len(ds))
		for _, d := range ds {
			cert := ""
			if d.Certificate != nil {
				cert = cmdutil.Status(d.Certificate.Status)
			}
			rows = append(rows, []string{d.Hostname, map[string]string{"generated": "tự sinh", "custom": "riêng"}[d.Kind], cmdutil.Status(d.Status), output.Dash(cert), d.ID})
		}
		a.P.Table([]string{"DOMAIN", "LOẠI", "TRẠNG THÁI", "CHỨNG CHỈ", "ID"}, rows)
		for _, d := range ds {
			if d.Kind == "custom" && d.Status == "pending" {
				printDNS(a, d)
			}
		}
	})
}

// printDNS in các bản ghi khách cần tạo ở nhà cung cấp DNS.
func printDNS(a *app.App, d api.Domain) {
	if len(d.DNS) == 0 {
		return
	}
	a.P.Printf("\nTạo các bản ghi sau cho %s rồi chạy `lenvps domain verify %s`:\n", output.S(d.Hostname), output.S(d.Hostname))
	rows := make([][]string, 0, len(d.DNS))
	for _, r := range d.DNS {
		rows = append(rows, []string{r.Type, r.Name, r.Value})
	}
	a.P.Table([]string{"LOẠI", "TÊN", "GIÁ TRỊ"}, rows)
}

func runAdd(a *app.App, raw string) error {
	host, err := validate.Hostname(raw)
	if err != nil {
		return cmdutil.Usagef("%v", err)
	}
	t, err := a.Resolve(true)
	if err != nil {
		return err
	}
	c, _ := a.Client()
	var d api.Domain
	body := map[string]string{"environment_id": t.EnvironmentID, "hostname": host}
	if err := c.Post(a.Ctx, api.Path("services", t.ServiceID, "domains"), body, &d); err != nil {
		return err
	}
	return a.Output(d, func() {
		a.P.Printf("Đã thêm %s (%s).\n", output.S(d.Hostname), output.S(cmdutil.Status(d.Status)))
		printDNS(a, d)
	})
}

// find tìm domain theo ID hoặc hostname trong service.
func find(a *app.App, ref string) (api.Domain, error) {
	_, ds, err := listDomains(a)
	if err != nil {
		return api.Domain{}, err
	}
	host, _ := validate.Hostname(ref)
	for _, d := range ds {
		if d.ID == ref || (host != "" && d.Hostname == host) {
			return d, nil
		}
	}
	return api.Domain{}, fmt.Errorf("service không có domain này ở môi trường đang chọn")
}

func runRemove(a *app.App, ref string) error {
	d, err := find(a, ref)
	if err != nil {
		return err
	}
	if d.Kind == "generated" {
		return cmdutil.Usagef("không gỡ được domain tự sinh")
	}
	if err := a.Confirm(fmt.Sprintf("Gỡ domain %s? App sẽ không còn nhận request qua domain này.", output.S(d.Hostname))); err != nil {
		return err
	}
	c, _ := a.Client()
	if err := c.Delete(a.Ctx, api.Path("domains", d.ID), nil); err != nil {
		return err
	}
	return a.Output(map[string]any{"removed": true, "domain": d}, func() { a.P.Printf("Đã gỡ %s.\n", output.S(d.Hostname)) })
}

func runVerify(a *app.App, ref string) error {
	d, err := find(a, ref)
	if err != nil {
		return err
	}
	c, _ := a.Client()
	var res api.Domain
	if err := c.Post(a.Ctx, api.Path("domains", d.ID, "verify"), nil, &res); err != nil {
		return err
	}
	return a.Output(res, func() {
		a.P.Printf("%s: %s\n", output.S(res.Hostname), output.S(cmdutil.Status(res.Status)))
		if res.Status == "pending" || res.Status == "failed" {
			printDNS(a, res)
		}
	})
}
