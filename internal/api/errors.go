package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lenvps/cli/internal/apiurl"
	"github.com/lenvps/cli/internal/termsafe"
)

// Error là phản hồi lỗi của API (docs/API.md mục 1): { error, code, field, reauth_url }.
type Error struct {
	Status    int    `json:"status"`
	Code      string `json:"code,omitempty"`
	Message   string `json:"error,omitempty"`
	Field     string `json:"field,omitempty"`
	RequestID string `json:"request_id,omitempty"`
	// ReauthURL đã kiểm cùng origin với API; rỗng nếu máy chủ không trả hoặc trả link lạ.
	ReauthURL string `json:"reauth_url,omitempty"`
	// RetryAfter: thời gian chờ của 429, 503 (thiếu header thì 2 giây; retryAfterSet cho biết có header).
	RetryAfter    time.Duration `json:"-"`
	retryAfterSet bool
	hint          string
}

// Mã lỗi của API.
const (
	CodeUnauthenticated    = "unauthenticated"
	CodeReauthRequired     = "reauth_required"
	CodeRateLimited        = "rate_limited"
	CodeNotFound           = "not_found"
	CodeWorkspaceSuspended = "workspace_suspended"
	CodeLogsUnavailable    = "logs_unavailable"
)

// ServerRetryAfter trả thời gian chờ máy chủ ghi trong Retry-After; ok = false khi không có header
// hợp lệ, để người gọi tự chọn mặc định.
func (e *Error) ServerRetryAfter() (d time.Duration, ok bool) { return e.RetryAfter, e.retryAfterSet }

func (e *Error) Error() string {
	msg := termsafe.Line(e.Message)
	if msg == "" {
		msg = defaultMessage(e.Status)
	}
	if e.Field != "" {
		msg += " (trường " + termsafe.Line(e.Field) + ")"
	}
	if e.hint != "" {
		msg += ". " + e.hint
	}
	if e.Status >= 500 && e.RequestID != "" {
		msg += " [mã tra cứu " + termsafe.Line(e.RequestID) + "]"
	}
	return msg
}

// Is cho phép errors.Is(err, &api.Error{Status: 404}).
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && (t.Status == 0 || t.Status == e.Status) && (t.Code == "" || t.Code == e.Code)
}

func defaultMessage(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return "Chưa đăng nhập, hoặc token đã hết hạn hay bị thu hồi"
	case http.StatusForbidden:
		return "Bạn không đủ quyền làm việc này"
	case http.StatusNotFound:
		return "Không tìm thấy, hoặc bạn không có quyền xem"
	case http.StatusConflict:
		return "Bị trùng với thứ đã có"
	case http.StatusRequestEntityTooLarge:
		return "Dữ liệu gửi lên quá lớn"
	case http.StatusPreconditionRequired:
		return "Việc này cần đăng nhập Google lại"
	case http.StatusTooManyRequests:
		return "Gọi quá nhanh"
	}
	if status >= 500 {
		return "Máy chủ LenVPS đang lỗi, thử lại sau"
	}
	if status >= 300 && status < 400 {
		return fmt.Sprintf("Máy chủ trả chuyển hướng (HTTP %d) mà CLI không theo", status)
	}
	return fmt.Sprintf("Máy chủ trả lỗi HTTP %d", status)
}

func (c *Client) readError(resp *http.Response) error {
	e := &Error{Status: resp.StatusCode, RequestID: resp.Header.Get("X-Request-Id")}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	var body struct {
		Error     string `json:"error"`
		Code      string `json:"code"`
		Field     string `json:"field"`
		ReauthURL string `json:"reauth_url"`
		RequestID string `json:"request_id"`
	}
	// Phản hồi không phải JSON (trang HTML của proxy…) thì chỉ dùng mã HTTP.
	if json.Unmarshal(raw, &body) == nil {
		e.Message, e.Code, e.Field = truncate(body.Error, 500), truncate(body.Code, 64), truncate(body.Field, 64)
		if body.RequestID != "" {
			e.RequestID = body.RequestID
		}
		if body.ReauthURL != "" {
			if u, err := apiurl.SafeLink(c.base, body.ReauthURL); err == nil {
				e.ReauthURL = u.String()
			}
		}
	}
	e.RequestID = truncate(e.RequestID, 100)
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		e.RetryAfter, e.retryAfterSet = parseRetryAfter(resp.Header.Get("Retry-After"), time.Now())
		if !e.retryAfterSet {
			e.RetryAfter = defaultRetryAfter
		}
	}
	e.hint = c.hint(e)
	return e
}

// hint: hướng dẫn tiếp theo cho từng loại lỗi.
func (c *Client) hint(e *Error) string {
	switch e.Status {
	case http.StatusUnauthorized:
		if c.TokenFromEnv {
			return "Kiểm lại LENVPS_TOKEN: token project có thể đã bị xoá hoặc sai"
		}
		return "Chạy `lenvps login` để đăng nhập lại"
	case http.StatusPreconditionRequired:
		link := e.ReauthURL
		if link == "" {
			link = apiurl.Origin(c.base)
		}
		return "Mở " + link + " trên trình duyệt, đăng nhập Google lại, rồi chạy lại lệnh này (trong 10 phút)"
	case http.StatusTooManyRequests:
		return fmt.Sprintf("Thử lại sau %d giây", int(e.RetryAfter.Round(time.Second)/time.Second))
	}
	if e.Code == CodeWorkspaceSuspended {
		return "Workspace đang bị ngưng vì chưa thanh toán: chỉ xem và thanh toán được"
	}
	return ""
}

// defaultRetryAfter: chờ bao lâu khi Retry-After thiếu hay hỏng.
const defaultRetryAfter = 2 * time.Second

// retryAfter đọc Retry-After dạng số giây hoặc ngày giờ HTTP. Thiếu hay hỏng thì chờ 2 giây.
func retryAfter(v string, now time.Time) time.Duration {
	if d, ok := parseRetryAfter(v, now); ok {
		return d
	}
	return defaultRetryAfter
}

func parseRetryAfter(v string, now time.Time) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		return time.Duration(min(n, 24*3600)) * time.Second, true
	}
	if t, err := http.ParseTime(v); err == nil {
		return max(t.Sub(now), 0), true
	}
	return 0, false
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
