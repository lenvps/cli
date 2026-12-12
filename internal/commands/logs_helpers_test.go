package commands_test

import (
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"
)

// step là một phản hồi của route log giả.
type step struct {
	status int
	header map[string]string
	body   any
}

func ok(body any) step { return step{status: 200, body: body} }

var (
	buildPath = "/api/v1/deployments/" + depID + "/logs/build"
	runPath   = "/api/v1/deployments/" + depID + "/logs/runtime"
)

// logPage dựng một LogPage.
func logPage(next string, done bool, lines ...any) map[string]any {
	if lines == nil {
		lines = []any{}
	}
	return map[string]any{"lines": lines, "next_cursor": next, "prev_cursor": "", "done": done,
		"partial": false, "truncated": false, "window": map[string]any{"since": "2026-12-11T00:00:00Z", "until": nil}}
}

func buildLine(text string, attempt int) map[string]any {
	return map[string]any{"ts": "2026-12-11T08:00:00Z", "text": text, "attempt": attempt}
}

func runLine(stream, text string) map[string]any {
	return map[string]any{"ts": "2026-12-11T08:00:00Z", "stream": stream, "text": text, "cut": false}
}

// logRoute trả lần lượt từng bước cho path; gọi thừa là lỗi. Gắn lại thì đếm lại từ đầu.
func (e *env) logRoute(path string, steps ...step) {
	var n atomic.Int32
	e.handle("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		i := int(n.Add(1)) - 1
		if i >= len(steps) {
			e.t.Errorf("gọi thừa %s?%s", path, r.URL.RawQuery)
			writeJSON(w, 500, nil)
			return
		}
		for k, v := range steps[i].header {
			w.Header().Set(k, v)
		}
		writeJSON(w, steps[i].status, steps[i].body)
	})
}

// queries trả query của các request GET tới path, theo thứ tự.
func (e *env) queries(path string) []url.Values {
	var out []url.Values
	for _, r := range e.requests("GET", path) {
		q, _ := url.ParseQuery(r.Query)
		out = append(out, q)
	}
	return out
}

// wantQuery kiểm từng cặp tham số; giá trị "" nghĩa là tham số phải vắng mặt.
func wantQuery(t *testing.T, q url.Values, kv ...string) {
	t.Helper()
	for i := 0; i < len(kv); i += 2 {
		k, v := kv[i], kv[i+1]
		if q.Get(k) != v || (v == "" && q.Has(k)) {
			t.Errorf("%s = %q, muốn %q (query %v)", k, q.Get(k), v, q)
		}
	}
}
