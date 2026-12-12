package commands_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Không phải terminal (bytes.Buffer): mọi escape bị bỏ, kể cả màu; OSC 8, bidi, rộng 0 không lọt ra.
func TestLogsRuntimeTailIsPlainText(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.linked(true)
	e.project()
	path := "/api/v1/services/" + svcID + "/logs/runtime"
	e.logRoute(path, ok(logPage("c1", false,
		runLine("stdout", "\x1b]8;;https://evil.example\x1b\\bấm vào\x1b]8;;\x1b\\"),
		runLine("stderr", "abc\u202edcba pay\u200bpal"),
		runLine("stdout", "lạ\x1b\x01x \x1b[31mđỏ\x1b[0m\x1b[2J"),
		map[string]any{"ts": "2026-12-11T08:00:01Z", "event": "die", "exit_code": 137},
		map[string]any{"ts": "2026-12-11T08:00:02Z", "event": "oom"},
		map[string]any{"ts": "2026-12-11T08:00:03Z", "dropped": 1200},
		map[string]any{"ts": "2026-12-11T08:00:04Z", "dropped": -1},
	)))
	out, errs, code := e.run("", "logs")
	if code != 0 {
		t.Fatalf("%d %s", code, errs)
	}
	stamp := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC).Local().Format("02/01 15:04:05")
	for _, want := range []string{
		stamp + " stdout bấm vào\n",
		stamp + " stderr abcdcba paypal\n",
		stamp + " stdout lạx đỏ\n",
		"Container đã dừng (mã thoát 137)\n",
		"Container bị dừng vì hết bộ nhớ (OOM)\n",
		"Đã bỏ 1200 dòng log vì vượt hạn mức\n",
		"Có thể đã mất một số dòng log, không rõ bao nhiêu\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("thiếu %q trong\n%s", want, out)
		}
	}
	if strings.ContainsAny(out, "\x1b\u202e\u200b") || strings.Contains(out, "evil") {
		t.Fatalf("escape lọt ra: %q", out)
	}
	q := e.queries(path)
	if len(q) != 1 {
		t.Fatalf("không follow chỉ đọc một trang mới nhất: %d request", len(q))
	}
	wantQuery(t, q[0], "environment_id", prodID, "from", "end", "limit", "200", "cursor", "")
}

func TestLogsHTTPFiltersAndLine(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.linked(true)
	e.project()
	path := "/api/v1/services/" + svcID + "/logs/http"
	e.logRoute(path,
		ok(logPage("c1", false,
			map[string]any{"ts": "2026-12-11T08:00:00Z", "method": "GET", "host": "shop.vn", "path": "/api/items\x1b[2J\nGIẢ 200",
				"status": 404, "duration_ms": 12, "bytes_out": 10, "client_ip": "203.0.113.x", "user_agent": "curl", "referer": "", "request_id": "r1"},
			map[string]any{"ts": "2026-12-11T08:00:01Z", "method": "POST", "path": "/up", "status": 502, "duration_ms": 1500, "client_ip": "2001:db8:abcd::/48"})),
		ok(logPage("c1", false)),
	)
	out, errs, code := e.run("", "logs", "--http", "--status", "4XX", "--filter", "/api", "--since", "2h")
	if code != 0 {
		t.Fatalf("%d %s", code, errs)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("path chèn xuống dòng phải vẫn là một dòng: %q", out)
	}
	if f := strings.Fields(lines[0]); !reflect.DeepEqual(f[2:], []string{"GET", "404", "12ms", "/api/items", "GIẢ", "200", "203.0.113.x"}) {
		t.Fatalf("%q", lines[0])
	}
	if f := strings.Fields(lines[1]); !reflect.DeepEqual(f[2:], []string{"POST", "502", "1.5s", "/up", "2001:db8:abcd::/48"}) {
		t.Fatalf("%q", lines[1])
	}
	q := e.queries(path)
	if len(q) != 2 {
		t.Fatalf("%d request", len(q))
	}
	wantQuery(t, q[0], "status", "4xx", "q", "/api", "from", "start", "limit", "1000", "environment_id", prodID)
	since, err := time.Parse(time.RFC3339, q[0].Get("since"))
	if d := time.Since(since); err != nil || d < 2*time.Hour-time.Minute || d > 2*time.Hour+time.Minute {
		t.Fatalf("since %q", q[0].Get("since"))
	}
	wantQuery(t, q[1], "cursor", "c1", "wait", "0", "since", q[0].Get("since"), "status", "4xx")
}

// --json: mỗi dòng một object JSON y như máy chủ trả; không qua termsafe nhưng ký tự bidi được
// viết lại dạng escape, JSON vẫn cùng nghĩa.
func TestLogsJSONIsNDJSON(t *testing.T) {
	e := newEnv(t)
	e.login("")
	lines := []any{
		runLine("stdout", "\x1b[31mđỏ\x1b[0m \u202e ẩn"),
		map[string]any{"ts": "2026-12-11T08:00:01Z", "event": "die", "exit_code": 1},
	}
	e.logRoute(runPath, ok(logPage("", true, lines...)))
	out, errs, code := e.run("", "logs", "--deployment", depID, "--json")
	if code != 0 {
		t.Fatalf("%d %s", code, errs)
	}
	if strings.Contains(out, "\u202e") || !strings.Contains(out, `\u202e`) || !strings.Contains(out, `\u001b[31m`) {
		t.Fatalf("%q", out)
	}
	rows := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(rows) != len(lines) {
		t.Fatalf("%d dòng: %q", len(rows), out)
	}
	for i, row := range rows {
		var got, want map[string]any
		if err := json.Unmarshal([]byte(row), &got); err != nil {
			t.Fatalf("dòng %d không phải object JSON: %v %q", i, err, row)
		}
		b, _ := json.Marshal(lines[i])
		json.Unmarshal(b, &want)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("dòng %d: %v, muốn %v", i, got, want)
		}
	}
}

func TestDeployWaitPrintsBuildLog(t *testing.T) {
	e := newEnv(t)
	deployServer(e, "active")
	e.logRoute(buildPath,
		ok(logPage("c1", false, buildLine("#5 RUN npm ci", 1))),
		ok(logPage("c2", true, buildLine("\x1b]0;tiêu đề giả\x07Build xong", 1))),
	)
	out, errs, code := e.run("", "deploy", "--wait", "--json")
	if code != 0 || decode(t, out)["status"] != "active" {
		t.Fatalf("%d %q %s", code, out, errs)
	}
	if !strings.Contains(errs, "#5 RUN npm ci\nBuild xong\n") || strings.Contains(errs, "\x1b") || strings.Contains(errs, "tiêu đề giả") {
		t.Fatalf("log build phải ra stderr, đã lọc: %q", errs)
	}
	q := e.queries(buildPath)
	if len(q) != 2 {
		t.Fatalf("%d request", len(q))
	}
	wantQuery(t, q[1], "cursor", "c1", "wait", "20")
}

// Máy chủ chưa có lệnh đọc log: --wait vẫn theo dõi trạng thái như trước.
func TestDeployWaitWithoutLogRoute(t *testing.T) {
	e := newEnv(t)
	deployServer(e, "active")
	_, errs, code := e.run("", "deploy", "--wait")
	if code != 0 || !strings.Contains(errs, "chưa hỗ trợ đọc log build") || !strings.Contains(errs, "đang chạy") {
		t.Fatalf("%d %s", code, errs)
	}
}
