// Package logstream đọc log qua API (docs/API.md mục 9, Log): phân trang bằng cursor, theo dõi
// bằng long-poll. Dùng chung cho `lenvps logs` và `deploy --wait`.
package logstream

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/lenvps/cli/internal/api"
)

// Kind là loại log, cũng là đoạn cuối của đường dẫn API.
type Kind string

const (
	Build   Kind = "build"
	Runtime Kind = "runtime"
	HTTP    Kind = "http"
)

const (
	// pollWait: số giây máy chủ giữ một lượt long-poll (tối đa API cho).
	pollWait = 20
	// tailLimit: mở log chạy, log mạng thì in chừng này dòng mới nhất (mặc định của API).
	tailLimit = 200
	// pageLimit: đọc tới thì lấy trang lớn nhất API cho, để ít request.
	pageLimit = 1000
	// Retry-After của 429, 503: thiếu thì chờ 5 giây; quá 5 phút thì chỉ chờ 5 phút; ít nhất 1 giây
	// để không gọi dồn.
	defaultRetry = 5 * time.Second
	maxRetry     = 300 * time.Second
	minRetry     = time.Second
)

// Source là chỗ đọc log và bộ lọc gửi kèm mọi request.
type Source struct {
	Kind Kind
	Path string
	// Query: environment_id, since, q, status… (không gồm cursor, wait, from, limit).
	Query url.Values
	// Tail: mở ở các dòng mới nhất (from=end) thay vì đọc từ dòng cũ nhất.
	Tail bool
}

// Reader đọc log. Sleep và Notify thay được trong test.
type Reader struct {
	Client *api.Client
	Sleep  func(context.Context, time.Duration) error
	// Notify in một dòng báo ra stderr.
	Notify func(string)
	// Follow: theo dõi tới khi log hết (done). Không follow: dừng khi đã đọc tới dòng mới nhất;
	// trang đầu bị 429, 503 thì báo lỗi ngay, các trang sau thì chờ rồi đọc tiếp để không thiếu dòng.
	Follow bool
}

var errNoCursor = errors.New("máy chủ không trả vị trí đọc tiếp (next_cursor) dù log chưa hết")

// Run đọc log từ src, gọi emit cho từng trang theo thứ tự. Bị huỷ thì trả lỗi của ctx.
func (r *Reader) Run(ctx context.Context, src Source, emit func(api.LogPage) error) error {
	first, limit := r.query(src, "", 0), pageLimit
	if src.Tail {
		first.Set("from", "end")
		limit = tailLimit
	} else {
		first.Set("from", "start")
	}
	first.Set("limit", strconv.Itoa(limit))
	page, err := r.fetch(ctx, src.Path, first, r.Follow)
	if err != nil {
		return err
	}
	if src.Tail && page.Partial {
		r.Notify("Tìm kiếm dừng vì chạm giới hạn quét: có thể còn dòng cũ hơn khớp. Thu hẹp bằng --since.")
	}
	if err := emit(page); err != nil {
		return err
	}
	// Trang from=end đã là các dòng mới nhất: không cần đọc dồn nữa.
	caughtUp, sent := src.Tail, ""
	for !page.Done {
		next := page.NextCursor
		if next == "" {
			return errNoCursor
		}
		more := !caughtUp && next != sent && r.hasMore(page, limit)
		if !more && !r.Follow {
			return nil
		}
		wait := 0
		if !more {
			wait = pollWait
		}
		limit = pageLimit
		if page, err = r.fetch(ctx, src.Path, r.query(src, next, wait), true); err != nil {
			return err
		}
		if err := emit(page); err != nil {
			return err
		}
		caughtUp, sent = false, next
	}
	return nil
}

// hasMore: còn dòng chưa đọc thì gọi tiếp ngay (wait=0). Follow: trang đầy hoặc dừng vì hết ngân
// sách quét (partial). Đọc một lần: cứ còn dòng là đọc tiếp, vì máy chủ có thể dừng trang sớm ở 2 MB.
func (r *Reader) hasMore(page api.LogPage, limit int) bool {
	if page.Partial {
		return true
	}
	if r.Follow {
		return len(page.Lines) >= limit
	}
	return len(page.Lines) > 0
}

func (r *Reader) query(src Source, cursor string, wait int) url.Values {
	q := url.Values{}
	for k, v := range src.Query {
		q[k] = append([]string(nil), v...)
	}
	if cursor != "" {
		q.Set("cursor", cursor)
		q.Set("limit", strconv.Itoa(pageLimit))
		q.Set("wait", strconv.Itoa(wait))
	}
	return q
}

// fetch gọi một trang. retry: bị 429 hay 503 thì chờ theo Retry-After rồi gọi lại; không thì báo lỗi.
func (r *Reader) fetch(ctx context.Context, path string, q url.Values, retry bool) (api.LogPage, error) {
	for {
		var page api.LogPage
		err := r.Client.GetOnce(ctx, path, q, &page)
		if err == nil {
			return page, nil
		}
		var ae *api.Error
		if !retry || !errors.As(err, &ae) || !retryable(ae.Status) {
			return page, err
		}
		wait := retryWait(ae)
		r.Notify(retryNote(ae.Status, wait))
		if err := r.Sleep(ctx, wait); err != nil {
			return page, err
		}
	}
}

func retryable(status int) bool {
	return status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable
}

func retryWait(e *api.Error) time.Duration {
	d, ok := e.ServerRetryAfter()
	if !ok {
		return defaultRetry
	}
	return min(max(d, minRetry), maxRetry)
}

func retryNote(status int, d time.Duration) string {
	secs := int(d.Round(time.Second) / time.Second)
	if status == http.StatusTooManyRequests {
		return fmt.Sprintf("Máy chủ báo gọi quá nhanh, chờ %d giây rồi đọc tiếp…", secs)
	}
	return fmt.Sprintf("Chưa đọc được log (máy chủ đang bận), chờ %d giây rồi thử lại…", secs)
}
