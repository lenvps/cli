package tools

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/buildinfo"
	"github.com/lenvps/cli/internal/credentials"
	"github.com/lenvps/cli/internal/linkfile"
	"github.com/lenvps/cli/internal/output"
	"github.com/lenvps/cli/internal/settings"
	"github.com/spf13/cobra"
)

type check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

type doctorResult struct {
	OK     bool    `json:"ok"`
	Checks []check `json:"checks"`
}

func doctorCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:         "doctor",
		Short:       "Kiểm cấu hình, token, kết nối, phiên bản",
		Annotations: tolerant,
		RunE:        func(*cobra.Command, []string) error { return runDoctor(a) },
	}
}

func runDoctor(a *app.App) error {
	var res doctorResult
	add := func(name string, err error, okDetail string) {
		c := check{Name: name, OK: err == nil, Detail: okDetail}
		if err != nil {
			c.Detail = err.Error()
		}
		res.Checks = append(res.Checks, c)
	}
	add("phiên bản", nil, fmt.Sprintf("lenvps %s (%s)", buildinfo.Version, buildinfo.Platform()))
	if a.Base() == nil {
		add("địa chỉ API", a.InitErr, "")
	} else {
		add("địa chỉ API", nil, a.Origin())
		add("thư mục cấu hình", checkConfigDir(a.ConfigDir()), a.ConfigDir())
		cred, src, err := a.Store().Load(a.Origin())
		add("token", tokenErr(cred, err), tokenDetail(cred, src))
		add("kết nối", connectivity(a, cred, err == nil), "máy chủ trả lời đúng")
		add("thư mục link", linkCheck(a), linkDetail(a))
	}
	res.OK = true
	for _, c := range res.Checks {
		res.OK = res.OK && c.OK
	}
	err := a.Output(res, func() {
		for _, c := range res.Checks {
			mark := "✓"
			if !c.OK {
				mark = "✗"
			}
			a.Printer().Printf("%s %-16s %s\n", mark, c.Name, output.S(c.Detail))
		}
	})
	if err == nil && !res.OK {
		err = errors.New("có mục kiểm không đạt (xem ✗ ở trên)")
	}
	return err
}

// checkConfigDir: thư mục cấu hình và các file trong đó không được để người khác đọc.
func checkConfigDir(dir string) error {
	st, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // chưa đăng nhập lần nào
	}
	if err != nil {
		return err
	}
	if st.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		return fmt.Errorf("%s có quyền %04o: chạy chmod 700 %s", dir, st.Mode().Perm(), dir)
	}
	if _, err := settings.Load(dir); err != nil {
		return err
	}
	p := filepath.Join(dir, credentials.FileName)
	if st, err := os.Stat(p); err == nil && st.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		return fmt.Errorf("%s có quyền %04o: chạy chmod 600 %s", p, st.Mode().Perm(), p)
	}
	return nil
}

func tokenErr(cred credentials.Credential, err error) error {
	if errors.Is(err, credentials.ErrNotLoggedIn) {
		return errors.New("chưa đăng nhập: chạy `lenvps login`")
	}
	if err != nil {
		return err
	}
	if !cred.ExpiresAt.IsZero() && time.Now().After(cred.ExpiresAt) {
		return errors.New("token đã hết hạn: chạy `lenvps login`")
	}
	return nil
}

func tokenDetail(cred credentials.Credential, src credentials.Source) string {
	s := "token " + map[string]string{"cli": "CLI", "project": "project"}[cred.Kind()] + ", lưu ở " + src.Label()
	if !cred.ExpiresAt.IsZero() {
		s += ", hết hạn " + cred.ExpiresAt.Local().Format("02/01/2006 15:04")
	}
	return s
}

// connectivity gọi GET /api/v1/session: có token CLI thì phải 200; không có token thì 401 dạng
// JSON của LenVPS (chứng tỏ đúng máy chủ, không phải trang của proxy hay mạng chặn).
func connectivity(a *app.App, cred credentials.Credential, haveToken bool) error {
	token := ""
	if haveToken && cred.Kind() == "cli" {
		token = cred.Token
	}
	c := api.New(a.Base(), token)
	c.Sleep = a.Sleep
	err := c.Get(a.Ctx, api.Path("session"), nil, &api.Session{})
	var ae *api.Error
	if token == "" && errors.As(err, &ae) && ae.Status == http.StatusUnauthorized && ae.Code == api.CodeUnauthenticated {
		return nil
	}
	if errors.As(err, &ae) && ae.Code == "" && ae.Status != http.StatusUnauthorized {
		return fmt.Errorf("máy chủ trả lời nhưng không giống API LenVPS (HTTP %d): kiểm lại --api-url hay LENVPS_API_URL", ae.Status)
	}
	return err
}

func linkCheck(a *app.App) error {
	_, _, err := a.Link()
	if errors.Is(err, linkfile.ErrNotLinked) {
		return nil
	}
	return err
}

func linkDetail(a *app.App) string {
	if _, dir, err := a.Link(); err == nil {
		return "đã gắn: " + linkfile.Path(dir)
	}
	return "thư mục này chưa gắn project (không bắt buộc)"
}
