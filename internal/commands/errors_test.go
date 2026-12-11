package commands_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestUnauthorizedSuggestsLogin(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.json("GET /api/v1/session", 401, map[string]string{"error": "Phiên đăng nhập đã hết hạn", "code": "unauthenticated"})
	_, errs, code := e.run("", "whoami")
	if code != 1 || !strings.Contains(errs, "lenvps login") || !strings.Contains(errs, "Phiên đăng nhập đã hết hạn") {
		t.Fatalf("%d %s", code, errs)
	}
}

func TestNotLoggedIn(t *testing.T) {
	e := newEnv(t)
	_, errs, code := e.run("", "whoami")
	if code != 1 || !strings.Contains(errs, "chưa đăng nhập") || len(e.reqs) != 0 {
		t.Fatalf("%d %s (requests %d)", code, errs, len(e.reqs))
	}
}

func TestReauthRequired428(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.linked(true)
	e.project()
	e.json("GET /api/v1/services/"+svcID, 200, map[string]any{"id": svcID, "slug": "api"})
	e.json("DELETE /api/v1/services/"+svcID, 428, map[string]string{"error": "Cần đăng nhập lại", "code": "reauth_required", "reauth_url": "/auth/google/reauth?next=/projects"})

	_, errs, code := e.run("", "service", "delete", "--yes")
	if code != 1 || !strings.Contains(errs, e.srv.URL+"/auth/google/reauth?next=/projects") || !strings.Contains(errs, "đăng nhập Google lại") {
		t.Fatalf("%d %s", code, errs)
	}
	// --json: lỗi dạng JSON trên stderr, stdout trống.
	out, errs, code := e.run("", "service", "delete", "--yes", "--json")
	if code != 1 || out != "" {
		t.Fatalf("%d stdout=%q", code, out)
	}
	m := decode(t, errs)
	if m["code"] != "reauth_required" || m["status"] != float64(428) || m["reauth_url"] != e.srv.URL+"/auth/google/reauth?next=/projects" {
		t.Fatalf("%s", errs)
	}
}

func TestRateLimited429Waits(t *testing.T) {
	e := newEnv(t)
	e.login("")
	var n atomic.Int32
	e.handle("GET /api/v1/workspaces", func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			w.Header().Set("Retry-After", "2")
			writeJSON(w, 429, map[string]string{"error": "Gọi quá nhanh", "code": "rate_limited"})
			return
		}
		writeJSON(w, 200, map[string]any{"items": []map[string]string{{"id": wsID, "name": "Cá nhân", "role": "owner", "status": "active"}}})
	})
	out, errs, code := e.run("", "workspace", "list")
	if code != 0 || !strings.Contains(out, "Cá nhân") || !strings.Contains(errs, "chờ 2 giây") {
		t.Fatalf("%d\n%s\n%s", code, out, errs)
	}
	if len(e.sleeps) != 1 || e.sleeps[0] != 2*time.Second {
		t.Fatalf("sleeps %v", e.sleeps)
	}
}

func TestInsecureAPIURLRejected(t *testing.T) {
	e := newEnv(t)
	e.login("")
	for _, u := range []string{"http://app.lenvps.vn", "http://192.168.1.10:3200", "http://localhost.evil.example"} {
		_, errs, code := e.run("", "--api-url", u, "whoami")
		if code != 1 || !strings.Contains(errs, "https://") {
			t.Fatalf("%s: %d %s", u, code, errs)
		}
	}
	if len(e.reqs) != 0 {
		t.Fatalf("đã gửi %d request tới địa chỉ bị cấm", len(e.reqs))
	}
}

func TestRedirectToOtherHostNotFollowed(t *testing.T) {
	e := newEnv(t)
	e.login("")
	var leaked atomic.Bool
	// Máy chủ thứ hai, khác cổng nên khác origin.
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Store(true) }))
	defer other.Close()
	e.handle("GET /api/v1/session", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/steal", http.StatusFound)
	})
	_, errs, code := e.run("", "whoami")
	if code != 1 || leaked.Load() || !strings.Contains(errs, "không theo chuyển hướng") {
		t.Fatalf("%d leaked=%v %s", code, leaked.Load(), errs)
	}
}

func TestEnvTokenUsedForCI(t *testing.T) {
	e := newEnv(t)
	e.login("") // có token CLI trong kho khoá, nhưng LENVPS_TOKEN phải thắng
	t.Setenv("LENVPS_TOKEN", projToken)
	e.json("GET /api/v1/services/"+svcID+"/deployments", 200, map[string]any{"items": []any{}})
	_, errs, code := e.run("", "deployments", "--project", projID, "--environment", prodID, "--service", svcID)
	if code != 0 {
		t.Fatalf("%d %s", code, errs)
	}
	r := e.requests("GET", "/api/v1/services/"+svcID+"/deployments")
	if len(r) != 1 || r[0].Auth != "Bearer "+projToken || !strings.Contains(r[0].Query, "environment_id="+prodID) {
		t.Fatalf("%+v", r)
	}
	t.Setenv("LENVPS_TOKEN", "not-a-token")
	if _, errs, code := e.run("", "whoami"); code != 1 || !strings.Contains(errs, "LENVPS_TOKEN sai định dạng") || strings.Contains(errs, "not-a-token") {
		t.Fatalf("%d %s", code, errs)
	}
}

func TestPendingCommandsSayNotSupported(t *testing.T) {
	e := newEnv(t)
	for _, name := range []string{"logs", "run", "connect", "ssh", "db", "up", "usage", "invoices", "template", "metrics"} {
		_, errs, code := e.run("", name, "-s", "api", "--follow")
		if code != 1 || !strings.Contains(errs, "chưa hỗ trợ") {
			t.Fatalf("%s: %d %s", name, code, errs)
		}
	}
	_, errs, _ := e.run("", "logs", "--json")
	if decode(t, errs)["code"] != "not_supported" {
		t.Fatalf("%s", errs)
	}
}

func TestUsageErrorsExit2(t *testing.T) {
	e := newEnv(t)
	for _, args := range [][]string{{"nope"}, {"workspace", "nope"}, {"whoami", "--bogus"}, {"workspace", "use"}, {"deploy", "--commit", "abc"}} {
		if _, errs, code := e.run("", args...); code != 2 {
			t.Errorf("%v: exit %d %s", args, code, errs)
		}
	}
}
