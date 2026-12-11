// Package auth: đăng nhập (device flow, docs/API.md mục 3), đăng xuất, xem tài khoản.
package auth

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/apiurl"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/buildinfo"
	"github.com/lenvps/cli/internal/credentials"
	"github.com/lenvps/cli/internal/output"
	"github.com/spf13/cobra"
)

// Commands trả login, logout, whoami.
func Commands(a *app.App) []*cobra.Command {
	return []*cobra.Command{loginCmd(a), logoutCmd(a), whoamiCmd(a)}
}

// userCodeRe: 8 ký tự từ chữ hoa và số 2–9, bỏ 0, O, 1, I; có hoặc không có gạch giữa.
var userCodeRe = regexp.MustCompile(`^[A-HJ-NP-Z2-9]{4}-?[A-HJ-NP-Z2-9]{4}$`)

func loginCmd(a *app.App) *cobra.Command {
	var noBrowser bool
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Đăng nhập bằng Google qua trình duyệt",
		Long: "Đăng nhập bằng Google qua trình duyệt.\n\n" +
			"CLI in một mã và link; mở link (trên máy này hoặc máy khác), đăng nhập Google, kiểm mã trùng rồi bấm Cho phép.\n" +
			"Token lưu trong kho khoá của hệ điều hành; không có kho khoá thì lưu file ~/.config/lenvps/credentials quyền 0600.",
		RunE: func(*cobra.Command, []string) error { return runLogin(a, noBrowser) },
	}
	cmd.Flags().BoolVar(&noBrowser, "no-browser", false, "Không tự mở trình duyệt, chỉ in link và mã")
	return cmd
}

type loginResult struct {
	APIURL    string    `json:"api_url"`
	User      *api.User `json:"user,omitempty"`
	ExpiresAt time.Time `json:"expires_at,omitzero"`
	Storage   string    `json:"storage"`
	// OldTokenRevokeError: lý do chưa thu hồi được token cũ của máy này; rỗng khi đã thu hồi hoặc không cần.
	OldTokenRevokeError string `json:"old_token_revoke_error,omitempty"`
}

func runLogin(a *app.App, noBrowser bool) error {
	if a.Getenv(credentials.EnvToken) != "" {
		a.P.Warnf("LENVPS_TOKEN đang được đặt: các lệnh sau vẫn dùng LENVPS_TOKEN thay cho lần đăng nhập này")
	}
	dc, link, err := startDevice(a)
	if err != nil {
		return err
	}
	a.P.Notef("Mở trang sau trên trình duyệt (máy này hoặc máy khác):\n\n  %s\n\nKiểm mã trên trang trùng với mã này rồi bấm Cho phép:\n\n  %s\n\nMã hết hạn sau %d phút. Đang chờ…",
		link, output.S(dc.UserCode), max(dc.ExpiresIn/60, 1))
	if !noBrowser {
		if err := a.OpenBrowser(link); err != nil {
			a.P.Notef("(Không mở được trình duyệt; hãy tự mở link trên.)")
		}
	}
	tok, err := pollToken(a, dc)
	if err != nil {
		return err
	}
	return finishLogin(a, tok)
}

// startDevice xin mã thiết bị và kiểm dữ liệu máy chủ trả về trước khi in hay mở.
func startDevice(a *app.App) (api.DeviceCode, string, error) {
	var dc api.DeviceCode
	body := map[string]string{"client_os": buildinfo.Platform(), "client_version": buildinfo.Version}
	if err := a.AnonClient().Post(a.Ctx, api.Path("cli", "device"), body, &dc); err != nil {
		return dc, "", err
	}
	if dc.DeviceCode == "" || len(dc.DeviceCode) > 512 || !userCodeRe.MatchString(dc.UserCode) {
		return dc, "", errors.New("máy chủ trả mã đăng nhập không hợp lệ")
	}
	u, err := apiurl.SafeLink(a.Base(), dc.VerificationURL)
	if err != nil {
		// Link lạ: không in, không mở; dùng trang /cli của chính máy chủ đang gọi.
		a.P.Warnf("%s; dùng trang /cli của %s", output.S(err.Error()), a.Origin())
		u, _ = apiurl.SafeLink(a.Base(), "/cli")
	}
	return dc, u.String(), nil
}

// pollToken hỏi token theo nhịp interval cho tới khi được cho phép, bị từ chối hay hết hạn
// (RFC 8628 mục 3.5: slow_down thì giãn thêm 5 giây cho mọi lần hỏi sau).
func pollToken(a *app.App, dc api.DeviceCode) (api.DeviceToken, error) {
	interval := time.Duration(clamp(dc.Interval, 1, 60, 5)) * time.Second
	deadline := time.Now().Add(time.Duration(clamp(dc.ExpiresIn, 30, 1800, 600)) * time.Second)
	c := a.AnonClient()
	netWarned := false
	for {
		if time.Now().After(deadline) {
			return api.DeviceToken{}, errExpired
		}
		if err := a.Sleep(a.Ctx, interval); err != nil {
			return api.DeviceToken{}, err
		}
		var tok api.DeviceToken
		err := c.Post(a.Ctx, api.Path("cli", "token"), map[string]string{"device_code": dc.DeviceCode}, &tok)
		if err == nil {
			return tok, nil
		}
		var ae *api.Error
		var ne *api.NetError
		switch {
		case errors.As(err, &ae) && ae.Status == http.StatusBadRequest && ae.Code == "authorization_pending":
		case errors.As(err, &ae) && ae.Status == http.StatusBadRequest && ae.Code == "slow_down":
			interval = min(interval+5*time.Second, 60*time.Second)
		case errors.As(err, &ae) && ae.Code == "expired_token":
			return api.DeviceToken{}, errExpired
		case errors.As(err, &ae) && ae.Code == "access_denied":
			return api.DeviceToken{}, errors.New("lượt đăng nhập đã bị từ chối trên trình duyệt")
		case errors.As(err, &ne):
			// Mạng chập chờn lúc người dùng đang bấm cho phép: hỏi tiếp tới khi mã hết hạn.
			if !netWarned {
				a.P.Notef("(Mạng chập chờn, đang thử lại: %v)", ne.Err)
				netWarned = true
			}
		default:
			return api.DeviceToken{}, err
		}
	}
}

var errExpired = errors.New("mã đăng nhập đã hết hạn: chạy lại `lenvps login`")

func clamp(v, lo, hi, def int) int {
	if v <= 0 {
		return def
	}
	return min(max(v, lo), hi)
}

// finishLogin lưu token mới, rồi mới thu hồi token cũ của máy này, rồi in tài khoản.
func finishLogin(a *app.App, tok api.DeviceToken) error {
	if err := credentials.CheckFormat(tok.Token, credentials.PrefixCLI); err != nil {
		return errors.New("máy chủ trả token sai định dạng: không lưu")
	}
	store := storedStore(a)
	old, _, oldErr := store.Load(a.Origin())
	if oldErr != nil {
		old = credentials.Credential{}
	}
	src, err := store.Save(a.Origin(), credentials.Credential{Token: tok.Token, TokenID: tok.ID, ExpiresAt: tok.ExpiresAt})
	if err != nil {
		return fmt.Errorf("không lưu được token: %w", err)
	}
	res := loginResult{APIURL: a.Origin(), ExpiresAt: tok.ExpiresAt, Storage: string(src)}
	// Đăng nhập mới đã xong: không thu hồi được token cũ chỉ là cảnh báo, không phải lỗi.
	if err := revokeOld(a, old, tok.Token); err != nil {
		res.OldTokenRevokeError = err.Error()
		a.P.Warnf("chưa thu hồi được token cũ của máy này trên máy chủ: %s. Thu hồi ở trang Tài khoản › Dòng lệnh trên web",
			strings.TrimSuffix(err.Error(), "."))
	}
	c := api.New(a.Base(), tok.Token)
	var s api.Session
	if err := c.Get(a.Ctx, api.Path("session"), nil, &s); err == nil {
		res.User = &s.User
	}
	return a.Output(res, func() {
		who := "(không đọc được thông tin tài khoản)"
		if res.User != nil {
			who = output.S(res.User.Name) + " <" + output.S(res.User.Email) + ">"
		}
		a.P.Printf("Đã đăng nhập %s: %s\n", a.Origin(), who)
		a.P.Printf("Token lưu ở: %s", src.Label())
		if !tok.ExpiresAt.IsZero() {
			a.P.Printf(", hết hạn %s", tok.ExpiresAt.Local().Format("02/01/2006 15:04"))
		}
		a.P.Println()
	})
}
