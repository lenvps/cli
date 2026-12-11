// Package app là ngữ cảnh chung của một lần chạy CLI: vào/ra, cờ chung, client API, token.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"time"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/apiurl"
	"github.com/lenvps/cli/internal/browser"
	"github.com/lenvps/cli/internal/credentials"
	"github.com/lenvps/cli/internal/output"
	"github.com/lenvps/cli/internal/paths"
	"github.com/lenvps/cli/internal/settings"
)

// App được tạo một lần cho mỗi lần chạy, các lệnh dùng chung.
type App struct {
	Ctx    context.Context
	In     io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Getenv func(string) string
	Cwd    string

	// Cờ chung, cobra ghi vào đây.
	JSON   bool
	APIURL string
	Yes    bool
	T      TargetFlags

	// Thay được trong test.
	OpenBrowser func(string) error
	Sleep       func(context.Context, time.Duration) error

	P *output.Printer
	// InitErr: cấu hình sai, giữ lại cho các lệnh vẫn chạy được khi cấu hình sai (doctor, version).
	InitErr   error
	base      *url.URL
	configDir string
	client    *api.Client
	cred      credentials.Credential
	credSrc   credentials.Source
}

// New tạo App với vào/ra thật của tiến trình.
func New(ctx context.Context, in io.Reader, stdout, stderr io.Writer) *App {
	cwd, _ := os.Getwd()
	return &App{
		Ctx: ctx, In: in, Stdout: stdout, Stderr: stderr,
		Getenv: os.Getenv, Cwd: cwd,
		OpenBrowser: browser.Open,
		Sleep:       sleep,
	}
}

// Init chạy sau khi cobra đọc cờ: dựng Printer, kiểm địa chỉ API và thư mục cấu hình ngay
// (fail-fast). Phần nào đúng vẫn được giữ, để doctor báo được phần sai.
func (a *App) Init() error {
	a.P = output.New(a.Stdout, a.Stderr, a.JSON)
	dir, dirErr := paths.ConfigDir()
	a.configDir = dir
	base, err := apiurl.Resolve(a.APIURL, a.Getenv(apiurl.EnvVar))
	if err != nil {
		return err
	}
	a.base = base
	return dirErr
}

// Printer an toàn cả khi Init chưa chạy (lỗi xảy ra trước khi đọc xong cờ).
func (a *App) Printer() *output.Printer {
	if a.P == nil {
		a.P = output.New(a.Stdout, a.Stderr, a.JSON)
	}
	return a.P
}

// Base là địa chỉ API đã kiểm.
func (a *App) Base() *url.URL { return a.base }

// Origin là "scheme://host" của API, khoá lưu token.
func (a *App) Origin() string { return apiurl.Origin(a.base) }

// ConfigDir là thư mục cấu hình.
func (a *App) ConfigDir() string { return a.configDir }

// Store trả kho token.
func (a *App) Store() *credentials.Store {
	return &credentials.Store{Dir: a.configDir, Getenv: a.Getenv}
}

// Settings đọc config.json.
func (a *App) Settings() (*settings.Settings, error) { return settings.Load(a.configDir) }

// AnonClient gọi API không kèm token (đăng nhập device flow).
func (a *App) AnonClient() *api.Client { return a.newClient("") }

// Client trả client đã kèm token; chưa đăng nhập thì báo cách đăng nhập.
func (a *App) Client() (*api.Client, error) {
	if a.client != nil {
		return a.client, nil
	}
	cred, src, err := a.Store().Load(a.Origin())
	if errors.Is(err, credentials.ErrNotLoggedIn) {
		return nil, fmt.Errorf("chưa đăng nhập vào %s: chạy `lenvps login` (trong CI đặt LENVPS_TOKEN)", a.Origin())
	}
	if err != nil {
		return nil, err
	}
	a.cred, a.credSrc = cred, src
	a.client = a.newClient(cred.Token)
	a.client.TokenFromEnv = src == credentials.SourceEnv
	return a.client, nil
}

// Credential trả token đang dùng (sau khi Client đã được gọi). Không in Token.
func (a *App) Credential() (credentials.Credential, credentials.Source) { return a.cred, a.credSrc }

func (a *App) newClient(token string) *api.Client {
	c := api.New(a.base, token)
	c.Sleep = a.Sleep
	c.Notify = func(msg string) { a.Printer().Notef("%s", msg) }
	return c
}

// Output in v dạng JSON khi có --json; ngược lại gọi human để in cho người đọc.
func (a *App) Output(v any, human func()) error {
	if a.JSON {
		return a.P.PrintJSON(v)
	}
	human()
	return nil
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
