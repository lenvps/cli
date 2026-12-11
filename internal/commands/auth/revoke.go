package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/credentials"
	"github.com/lenvps/cli/internal/validate"
)

// revokeTimeout: máy chủ không trả lời thì logout không nên treo lâu, token trên máy vẫn bị xoá.
const revokeTimeout = 20 * time.Second

// errTokenInvalid: máy chủ trả 401, tức token đã hết hạn hoặc đã bị thu hồi.
var errTokenInvalid = errors.New("máy chủ báo token không còn hợp lệ (có thể đã hết hạn hoặc đã bị thu hồi trước đó)")

// storedStore đọc, ghi token đã lưu trên máy và bỏ qua LENVPS_TOKEN: biến đó do người dùng
// đặt, CLI không thu hồi hay xoá nó.
func storedStore(a *app.App) *credentials.Store {
	return &credentials.Store{Dir: a.ConfigDir(), Getenv: func(k string) string {
		if k == credentials.EnvToken {
			return ""
		}
		return a.Getenv(k)
	}}
}

// notRevokedError: token có thể vẫn dùng được trên máy chủ. Unwrap giữ lỗi gốc để Ctrl-C vẫn ra mã 130.
type notRevokedError struct{ err error }

func (e *notRevokedError) Error() string {
	return "CHƯA thu hồi được token trên máy chủ: " + strings.TrimSuffix(e.err.Error(), ".") +
		". Nếu token còn hạn, nó vẫn dùng được: thu hồi ở trang Tài khoản › Dòng lệnh trên web"
}

func (e *notRevokedError) Unwrap() error { return e.err }

// revokeOld thu hồi token cũ của máy này, gọi sau khi token mới đã lưu xong. Token cũ dùng chính
// nó làm Bearer nên mục current là token cũ, không bao giờ là token mới. Token cũ đã hết hạn,
// 401 hay 404 thì coi như xong; lỗi khác trả lại để cảnh báo.
func revokeOld(a *app.App, old credentials.Credential, newToken string) error {
	if old.Token == "" || subtle.ConstantTimeCompare([]byte(old.Token), []byte(newToken)) == 1 {
		return nil
	}
	if !old.ExpiresAt.IsZero() && !time.Now().Before(old.ExpiresAt) {
		return nil
	}
	err := revokeCurrent(a, old.Token)
	if errors.Is(err, errTokenInvalid) || errors.Is(err, &api.Error{Status: http.StatusNotFound}) {
		return nil
	}
	return err
}

// revokeCurrent thu hồi chính token đang dùng: tìm mục current trong GET /me/tokens, rồi
// DELETE /me/tokens/{id}. Trả lỗi đã viết lại cho người dùng đọc.
func revokeCurrent(a *app.App, token string) error {
	ctx, cancel := context.WithTimeout(a.Ctx, revokeTimeout)
	defer cancel()
	c := api.New(a.Base(), token)
	id, err := currentTokenID(ctx, c)
	if err != nil {
		return revokeReason(err)
	}
	err = c.Delete(ctx, api.Path("me", "tokens", id), nil)
	// 404: token vừa bị thu hồi ở nơi khác giữa hai request, kết quả vẫn là không còn dùng được.
	if err == nil || errors.Is(err, &api.Error{Status: http.StatusNotFound}) {
		return nil
	}
	return revokeReason(err)
}

// currentTokenID đọc hết các trang của /me/tokens và trả ID của mục duy nhất có current.
func currentTokenID(ctx context.Context, c *api.Client) (string, error) {
	toks, err := api.ListAll[api.CLIToken](ctx, c, api.Path("me", "tokens"), nil)
	if err != nil {
		return "", err
	}
	var ids []string
	for _, t := range toks {
		if t.Current {
			ids = append(ids, t.ID)
		}
	}
	switch {
	case len(ids) == 0:
		return "", errors.New("máy chủ không đánh dấu token nào là token đang dùng")
	case len(ids) > 1:
		// Không đoán: thu hồi nhầm token của máy khác còn tệ hơn không thu hồi.
		return "", fmt.Errorf("máy chủ đánh dấu %d token là token đang dùng", len(ids))
	case !validate.UUID(ids[0]):
		return "", errors.New("máy chủ trả ID token sai định dạng")
	}
	return ids[0], nil
}

func revokeReason(err error) error {
	var ae *api.Error
	switch {
	case errors.As(err, &ae) && ae.Status == http.StatusUnauthorized:
		return errTokenInvalid
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("máy chủ không trả lời trong %d giây", int(revokeTimeout.Seconds()))
	}
	return err
}
