package auth

import (
	"errors"

	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/credentials"
	"github.com/spf13/cobra"
)

func logoutCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Đăng xuất: thu hồi token trên máy chủ và xoá token trên máy này",
		RunE:  func(*cobra.Command, []string) error { return runLogout(a) },
	}
}

type logoutResult struct {
	APIURL          string `json:"api_url"`
	WasLoggedIn     bool   `json:"was_logged_in"`
	RevokedOnServer bool   `json:"revoked_on_server"`
	// RevokeError: lý do chưa thu hồi được trên máy chủ (rỗng khi đã thu hồi hoặc chưa đăng nhập).
	RevokeError  string `json:"revoke_error,omitempty"`
	RemovedLocal bool   `json:"removed_local"`
	EnvTokenSet  bool   `json:"env_token_set"`
}

func runLogout(a *app.App) error {
	res := logoutResult{APIURL: a.Origin(), EnvTokenSet: a.Getenv(credentials.EnvToken) != ""}
	stored := storedStore(a)
	cred, _, err := stored.Load(a.Origin())
	var revokeErr error
	switch {
	case errors.Is(err, credentials.ErrNotLoggedIn):
	case err != nil:
		// File hỏng hay quyền rộng: vẫn xoá để không còn token nằm lại.
		a.P.Warnf("%v", err)
		res.WasLoggedIn = true
		revokeErr = errors.New("không đọc được token đã lưu")
	default:
		res.WasLoggedIn = true
		// Lỗi mạng hay 401 không chặn việc xoá trên máy: người dùng muốn token rời khỏi máy này.
		revokeErr = revokeCurrent(a, cred.Token)
		res.RevokedOnServer = revokeErr == nil
	}
	if revokeErr != nil {
		res.RevokeError = revokeErr.Error()
	}
	if res.WasLoggedIn {
		if err := stored.Delete(a.Origin()); err != nil {
			return err
		}
		res.RemovedLocal = true
	}
	if err := a.Output(res, func() { printLogout(a, res) }); err != nil {
		return err
	}
	// Token có thể còn sống trên máy chủ: thoát mã 1 để script `set -e` biết (fail-fast).
	if revokeErr != nil {
		return &notRevokedError{err: revokeErr}
	}
	return nil
}

func printLogout(a *app.App, res logoutResult) {
	switch {
	case !res.WasLoggedIn:
		a.P.Printf("Chưa đăng nhập vào %s trên máy này.\n", res.APIURL)
	case res.RevokedOnServer:
		a.P.Printf("Đã đăng xuất: token đã bị thu hồi trên máy chủ và xoá khỏi máy này.\n")
	default:
		// Phần chưa thu hồi được in ở dòng lỗi (stderr) khi lệnh thoát mã 1.
		a.P.Printf("Đã xoá token khỏi máy này.\n")
	}
	if res.EnvTokenSet {
		a.P.Printf("LENVPS_TOKEN vẫn đang được đặt trong môi trường: bỏ nó đi (unset LENVPS_TOKEN); token project thu hồi trên web.\n")
	}
}
