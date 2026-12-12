package commands_test

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLogsBuildFollowPagesUntilDone(t *testing.T) {
	e := newEnv(t)
	e.login("")
	full := make([]any, 1000)
	for i := range full {
		full[i] = buildLine(fmt.Sprintf("dòng %d", i), 1)
	}
	partial := logPage("c3", false)
	partial["partial"] = true
	e.logRoute(buildPath,
		ok(logPage("c1", false, buildLine("#1 FROM node", 1), buildLine("== Lần thử 2", 2))),
		ok(logPage("c2", false, full...)),
		ok(partial),
		ok(logPage("c4", true, buildLine("xong", 2))),
	)
	out, errs, code := e.run("", "logs", "--build", "-f", "--deployment", depID)
	if code != 0 {
		t.Fatalf("%d %s", code, errs)
	}
	if !strings.HasPrefix(out, "#1 FROM node\n[lần thử 2] == Lần thử 2\ndòng 0\n") || !strings.HasSuffix(out, "dòng 999\n[lần thử 2] xong\n") {
		t.Fatalf("%q…", out[:min(len(out), 200)])
	}
	q := e.queries(buildPath)
	if len(q) != 4 {
		t.Fatalf("%d request, muốn 4 (dừng khi done)", len(q))
	}
	wantQuery(t, q[0], "from", "start", "limit", "1000", "cursor", "", "wait", "")
	wantQuery(t, q[1], "cursor", "c1", "wait", "20") // trang chưa đầy: long-poll
	wantQuery(t, q[2], "cursor", "c2", "wait", "0")  // trang đầy: đọc tiếp ngay
	wantQuery(t, q[3], "cursor", "c3", "wait", "0")  // partial: đọc tiếp ngay
}

func TestLogsBuildWithoutDeploymentUsesLatest(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.linked(true)
	e.project()
	old := "88888888-8888-4888-8888-888888888888"
	e.json("GET /api/v1/services/"+svcID+"/deployments", 200, map[string]any{"items": []map[string]any{
		{"id": old, "status": "superseded", "created_at": "2026-12-09T08:00:00Z"},
		{"id": depID, "status": "building", "created_at": "2026-12-11T08:00:00Z"},
	}})
	e.logRoute(buildPath,
		ok(logPage("c1", false, buildLine("Step 1/3", 1), buildLine("ERROR: npm ci", 1))),
		ok(logPage("c1", false)),
	)
	// Không follow: đọc tới dòng mới nhất rồi dừng. --filter của log build lọc ngay trên máy.
	out, errs, code := e.run("", "logs", "--build", "--filter", "error")
	if code != 0 || out != "ERROR: npm ci\n" {
		t.Fatalf("%d %q %s", code, out, errs)
	}
	q := e.queries(buildPath)
	if len(q) != 2 {
		t.Fatalf("%d request", len(q))
	}
	wantQuery(t, q[0], "from", "start", "q", "")
	wantQuery(t, q[1], "cursor", "c1", "wait", "0")
	if r := e.requests("GET", "/api/v1/services/"+svcID+"/deployments"); len(r) != 1 || !strings.Contains(r[0].Query, "environment_id="+prodID) {
		t.Fatalf("%+v", r)
	}
}

func TestLogsFollowHonorsRetryAfter(t *testing.T) {
	e := newEnv(t)
	e.login("")
	unavailable := map[string]string{"error": "Chưa đọc được log, thử lại sau", "code": "logs_unavailable"}
	e.logRoute(runPath,
		step{429, map[string]string{"Retry-After": "7"}, map[string]string{"error": "Gọi quá nhanh", "code": "rate_limited"}},
		step{503, nil, unavailable},
		step{503, map[string]string{"Retry-After": "9999"}, unavailable},
		ok(logPage("c1", true, runLine("stdout", "đã chạy"))),
	)
	out, errs, code := e.run("", "logs", "-f", "--deployment", depID)
	if code != 0 || !strings.Contains(out, "đã chạy") {
		t.Fatalf("%d %q %s", code, out, errs)
	}
	// Đồng hồ giả: 7 giây như máy chủ, thiếu header thì 5 giây, quá dài thì 300 giây.
	if want := []time.Duration{7 * time.Second, 5 * time.Second, 300 * time.Second}; !reflect.DeepEqual(e.sleeps, want) {
		t.Fatalf("sleeps %v, muốn %v", e.sleeps, want)
	}
	if strings.Count(errs, "\n") != 3 || !strings.Contains(errs, "chờ 7 giây") || !strings.Contains(errs, "chờ 300 giây") {
		t.Fatalf("mỗi lần chờ một dòng báo: %q", errs)
	}
	for _, q := range e.queries(runPath) {
		wantQuery(t, q, "from", "end", "limit", "200", "cursor", "") // gọi lại đúng request cũ
	}

	// Không follow, trang đầu bị 429 hay 503: báo lỗi và thoát ngay, không chờ.
	e.logRoute(runPath, step{503, map[string]string{"Retry-After": "3"}, unavailable})
	_, errs, code = e.run("", "logs", "--deployment", depID)
	if code != 1 || !strings.Contains(errs, "Chưa đọc được log") || len(e.sleeps) != 3 {
		t.Fatalf("%d %q sleeps=%v", code, errs, e.sleeps)
	}
	e.logRoute(runPath, step{429, map[string]string{"Retry-After": "3"}, map[string]string{"error": "Gọi quá nhanh", "code": "rate_limited"}})
	if _, errs, code = e.run("", "logs", "--deployment", depID); code != 1 || len(e.sleeps) != 3 {
		t.Fatalf("%d %q sleeps=%v", code, errs, e.sleeps)
	}
}

// Không follow nhưng đã lấy xong trang đầu: bị 429, 503 thì chờ rồi đọc tiếp, không bỏ dở giữa chừng.
func TestLogsReadOnceWaitsAfterFirstPage(t *testing.T) {
	e := newEnv(t)
	e.login("")
	limited := step{429, map[string]string{"Retry-After": "4"}, map[string]string{"error": "Gọi quá nhanh", "code": "rate_limited"}}
	e.logRoute(runPath,
		ok(logPage("c1", false, runLine("stdout", "trang 1"))),
		limited,
		step{503, nil, map[string]string{"error": "Chưa đọc được log, thử lại sau", "code": "logs_unavailable"}},
		ok(logPage("c2", false, runLine("stdout", "trang 2"))),
		ok(logPage("c2", false)),
	)
	out, errs, code := e.run("", "logs", "--deployment", depID, "--since", "48h")
	if code != 0 || !strings.Contains(out, "trang 1") || !strings.Contains(out, "trang 2") {
		t.Fatalf("%d %q %s", code, out, errs)
	}
	if want := []time.Duration{4 * time.Second, 5 * time.Second}; !reflect.DeepEqual(e.sleeps, want) {
		t.Fatalf("sleeps %v, muốn %v", e.sleeps, want)
	}
	if strings.Count(errs, "\n") != 2 || !strings.Contains(errs, "chờ 4 giây") || !strings.Contains(errs, "chờ 5 giây") {
		t.Fatalf("mỗi lần chờ một dòng báo: %q", errs)
	}
	q := e.queries(runPath)
	if len(q) != 5 {
		t.Fatalf("%d request", len(q))
	}
	for _, i := range []int{1, 2, 3} {
		wantQuery(t, q[i], "cursor", "c1", "wait", "0") // gọi lại đúng trang đang đọc
	}
}

// Ctrl-C trong lúc chờ Retry-After khi đọc một lần: thoát 130 như mọi lệnh, không in thêm gì.
func TestLogsReadOnceCtrlCWhileWaiting(t *testing.T) {
	e := newEnv(t)
	e.login("")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var n atomic.Int32
	e.handle("GET "+runPath, func(w http.ResponseWriter, r *http.Request) {
		switch n.Add(1) {
		case 1:
			writeJSON(w, 200, logPage("c1", false, runLine("stdout", "trang 1")))
		case 2:
			cancel() // người dùng bấm Ctrl-C trong lúc CLI chờ
			w.Header().Set("Retry-After", "4")
			writeJSON(w, 429, map[string]string{"error": "Gọi quá nhanh", "code": "rate_limited"})
		default:
			writeJSON(w, 200, logPage("c2", false, runLine("stdout", "không được in")))
		}
	})
	out, errs, code := e.runCtx(ctx, "", "logs", "--deployment", depID, "--since", "1h")
	if code != 130 || strings.Contains(out, "không được in") || !strings.Contains(out, "trang 1") {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if n.Load() != 2 {
		t.Fatalf("đã gọi %d request sau Ctrl-C", n.Load()-2)
	}
}

func TestLogsFollowCtrlCExitsZero(t *testing.T) {
	e := newEnv(t)
	e.login("")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var n atomic.Int32
	e.handle("GET "+runPath, func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			writeJSON(w, 200, logPage("c1", false, runLine("stdout", "trước Ctrl-C")))
			return
		}
		cancel() // người dùng bấm Ctrl-C giữa lúc long-poll
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})
	out, errs, code := e.runCtx(ctx, "", "logs", "-f", "--deployment", depID)
	if code != 0 || errs != "" || !strings.Contains(out, "trước Ctrl-C") {
		t.Fatalf("%d %q %q", code, out, errs)
	}
}

func TestLogsRejectsBadInputBeforeNetwork(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.linked(true)
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	for _, args := range [][]string{
		{"--build", "--http"},
		{"--deploy", "--build"},
		{"--since", "31d"},
		{"--since", "800h"},
		{"--since", "2020-01-01T00:00:00Z"},
		{"--since", future},
		{"--since", "hôm qua"},
		{"--since", "-1h"},
		{"--since", "0d"},
		{"--build", "--since", "1h"},
		{"--filter", "a\nb"},
		{"--filter", strings.Repeat("x", 101)},
		{"--filter", "pay\u200bpal"},
		{"--filter", "\u202eabc"},
		{"--filter", "\x1b[2J"},
		{"--status", "4xx"},
		{"--http", "--status", "600"},
		{"--http", "--status", "4xxx"},
		{"--http", "--status", "40"},
		{"--deployment", "xyz"},
		{"--deployment", "../../etc"},
		{"--deployment", "6666666"},
		{"thừa"},
	} {
		if _, errs, code := e.run("", append([]string{"logs"}, args...)...); code != 2 {
			t.Errorf("%q: %d %s", args, code, errs)
		}
	}
	if len(e.reqs) != 0 {
		t.Fatalf("đã gọi mạng %d lần trước khi kiểm input", len(e.reqs))
	}
}
