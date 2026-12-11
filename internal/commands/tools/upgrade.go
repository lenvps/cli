package tools

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/buildinfo"
	"github.com/lenvps/cli/internal/selfupdate"
	"github.com/spf13/cobra"
)

// EnvReleaseURL đổi nơi tải bản phát hành (thử nghiệm, máy chủ phát hành riêng).
const EnvReleaseURL = "LENVPS_RELEASE_URL"

// executable thay được trong test.
var executable = os.Executable

type upgradeResult struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Updated bool   `json:"updated"`
	Path    string `json:"path,omitempty"`
}

func upgradeCmd(a *app.App) *cobra.Command {
	var checkOnly bool
	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Tải bản mới, kiểm chữ ký và SHA-256 rồi thay file đang chạy",
		RunE:  func(*cobra.Command, []string) error { return runUpgrade(a, checkOnly) },
	}
	cmd.Flags().BoolVar(&checkOnly, "check", false, "Chỉ xem có bản mới không")
	return cmd
}

func runUpgrade(a *app.App, checkOnly bool) error {
	keys, err := selfupdate.Keys()
	if err != nil {
		return err
	}
	if len(keys) == 0 {
		return errors.New("bản build này chưa nhúng khoá công khai phát hành nên không tự nâng cấp được; tải bản mới ở https://github.com/lenvps/cli/releases")
	}
	src := a.Getenv(EnvReleaseURL)
	if strings.TrimSpace(src) == "" {
		src = selfupdate.DefaultReleaseURL
	}
	f, err := selfupdate.NewFetcher(src, &http.Client{Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment, TLSClientConfig: api.TLSConfig(), TLSHandshakeTimeout: 10 * time.Second,
	}})
	if err != nil {
		return err
	}
	f.Headers = map[string]string{"User-Agent": buildinfo.UserAgent()}
	m, err := f.Latest(a.Ctx, keys)
	if err != nil {
		return err
	}
	res := upgradeResult{Current: buildinfo.Version, Latest: m.Version}
	if !selfupdate.Newer(m.Version, buildinfo.Version) || checkOnly {
		return a.Output(res, func() { printCheck(a, res) })
	}
	want, err := m.For(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	exe, err := executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return err
	}
	if cmd := selfupdate.ManagedBy(exe); cmd != "" {
		return errors.New("CLI được cài bằng trình quản lý gói: nâng cấp bằng `" + cmd + "`")
	}
	if err := f.Install(a.Ctx, want, exe); err != nil {
		return err
	}
	res.Updated, res.Path = true, exe
	return a.Output(res, func() {
		a.P.Printf("Đã nâng cấp %s từ %s lên %s (đã kiểm chữ ký và SHA-256).\n", exe, res.Current, res.Latest)
	})
}

func printCheck(a *app.App, res upgradeResult) {
	if selfupdate.Newer(res.Latest, res.Current) {
		a.P.Printf("Có bản mới %s (đang dùng %s): chạy `lenvps upgrade`.\n", res.Latest, res.Current)
		return
	}
	a.P.Printf("Đang dùng bản mới nhất (%s).\n", res.Current)
}
