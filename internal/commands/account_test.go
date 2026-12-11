package commands_test

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/lenvps/cli/internal/credentials"
)

const otherTokID = "88888888-8888-4888-8888-888888888888"

// tokensPaged mô phỏng GET /me/tokens hai trang; token đang gọi nằm ở trang hai.
func tokensPaged(e *env, currentID string) {
	e.handle("GET /api/v1/me/tokens", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+cliToken {
			writeJSON(w, 401, map[string]string{"code": "unauthenticated"})
			return
		}
		if r.URL.Query().Get("cursor") == "" {
			writeJSON(w, 200, map[string]any{"items": []map[string]any{{"id": otherTokID, "name": "CLI linux", "current": false}}, "next_cursor": "c2"})
			return
		}
		writeJSON(w, 200, map[string]any{"items": []map[string]any{{"id": currentID, "name": "CLI darwin", "current": currentID != ""}}})
	})
}

func storedToken(e *env) bool {
	_, _, err := (&credentials.Store{Dir: e.cfg, Getenv: os.Getenv}).Load(e.srv.URL)
	return err == nil
}

func TestLogoutRevokesCurrentToken(t *testing.T) {
	e := newEnv(t)
	e.login("")
	tokensPaged(e, tokID)
	e.handle("DELETE /api/v1/me/tokens/{id}", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	out, errs, code := e.run("", "logout", "--json")
	m := decode(t, out)
	if code != 0 || m["revoked_on_server"] != true || m["removed_local"] != true || m["revoke_error"] != nil {
		t.Fatalf("%d %s %s", code, out, errs)
	}
	lists := e.requests("GET", "/api/v1/me/tokens")
	if len(lists) != 2 || !strings.Contains(lists[0].Query, "limit=100") || !strings.Contains(lists[1].Query, "cursor=c2") {
		t.Fatalf("phân trang sai: %+v", lists)
	}
	if d := e.requests("DELETE", "/api/v1/me/tokens/"+tokID); len(d) != 1 || d[0].Auth != "Bearer "+cliToken {
		t.Fatalf("DELETE: %+v", d)
	}
	if len(e.requests("DELETE", "/api/v1/me/tokens/"+otherTokID)) != 0 {
		t.Fatal("thu hồi nhầm token của máy khác")
	}
	if storedToken(e) {
		t.Fatal("token còn trên máy sau logout")
	}
	if out, _, code := e.run("", "logout"); code != 0 || !strings.Contains(out, "Chưa đăng nhập") {
		t.Fatalf("logout lần hai: %d %s", code, out)
	}
}

// Không thu hồi được trên máy chủ: vẫn xoá trên máy, báo rõ, không gọi DELETE bừa.
func TestLogoutServerFailures(t *testing.T) {
	cases := map[string]struct {
		setup func(e *env)
		want  string
	}{
		"mạng": {func(e *env) {
			e.handle("GET /api/v1/me/tokens", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
		}, "không kết nối được"},
		"401": {func(e *env) {
			e.json("GET /api/v1/me/tokens", 401, map[string]string{"code": "unauthenticated", "error": "Token đã hết hạn"})
		}, "không còn hợp lệ"},
		"không có current": {func(e *env) { tokensPaged(e, "") }, "không đánh dấu"},
		"DELETE 401": {func(e *env) {
			tokensPaged(e, tokID)
			e.json("DELETE /api/v1/me/tokens/{id}", 401, map[string]string{"code": "unauthenticated"})
		}, "không còn hợp lệ"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.login("")
			tc.setup(e)
			// Token có thể còn sống trên máy chủ: mã 1 cho script `set -e`, nhưng token trên máy vẫn bị xoá.
			out, errs, code := e.run("", "logout", "--json")
			m := decode(t, out)
			if code != 1 || m["revoked_on_server"] != false || m["removed_local"] != true ||
				!strings.Contains(m["revoke_error"].(string), tc.want) || storedToken(e) {
				t.Fatalf("%d %s %s", code, out, errs)
			}
			if !strings.Contains(decode(t, errs)["error"].(string), "CHƯA thu hồi được token trên máy chủ") {
				t.Fatalf("lỗi JSON trên stderr: %s", errs)
			}
			if name != "DELETE 401" && len(e.requests("DELETE", "/api/v1/me/tokens/"+tokID)) != 0 {
				t.Fatal("không biết token hiện tại mà vẫn gọi DELETE")
			}
			e.login("")
			out, errs, code = e.run("", "logout")
			if code != 1 || !strings.Contains(out, "Đã xoá token khỏi máy này") || storedToken(e) ||
				!strings.Contains(errs, "Lỗi: CHƯA thu hồi được token trên máy chủ: ") || !strings.Contains(errs, tc.want) ||
				!strings.Contains(errs, "Tài khoản › Dòng lệnh") {
				t.Fatalf("thông báo chữ: %d %s %s", code, out, errs)
			}
		})
	}
}

func TestWhoamiCLIToken(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.json("GET /api/v1/session", 200, map[string]any{
		"user":       map[string]string{"id": "u1", "email": "an@gmail.com", "name": "An"},
		"csrf_token": "", "reauth_valid_until": nil,
		"workspaces": []map[string]string{{"id": wsID, "name": "Cá nhân", "role": "owner", "status": "active"}},
	})
	out, errs, code := e.run("", "whoami")
	if code != 0 || !strings.Contains(out, "An <an@gmail.com>") || !strings.Contains(out, "Cá nhân") {
		t.Fatalf("%d %s %s", code, out, errs)
	}
	out, _, _ = e.run("", "whoami", "--json")
	if m := decode(t, out); m["user"].(map[string]any)["email"] != "an@gmail.com" || strings.Contains(out, "csrf") {
		t.Fatalf("%s", out)
	}
	if r := e.requests("GET", "/api/v1/session"); r[0].Auth != "Bearer "+cliToken {
		t.Fatalf("%+v", r)
	}
}

func TestWhoamiProjectToken(t *testing.T) {
	e := newEnv(t)
	t.Setenv("LENVPS_TOKEN", projToken)
	e.json("GET /api/v1/session", 403, map[string]string{"code": "forbidden", "error": "Token project không có phiên"})
	out, errs, code := e.run("", "whoami")
	if code != 0 || !strings.Contains(out, "token project") || !strings.Contains(out, "không gắn với người dùng") {
		t.Fatalf("%d %s %s", code, out, errs)
	}
	out, _, _ = e.run("", "whoami", "--json")
	if m := decode(t, out); m["token"].(map[string]any)["kind"] != "project" || m["user"] != nil {
		t.Fatalf("%s", out)
	}
	if r := e.requests("GET", "/api/v1/session"); r[0].Auth != "Bearer "+projToken {
		t.Fatalf("%+v", r)
	}
	// 401 là token hỏng thật, không được nói nhẹ thành "token project".
	e.json("GET /api/v1/session", 401, map[string]string{"code": "unauthenticated"})
	if _, errs, code := e.run("", "whoami"); code != 1 || !strings.Contains(errs, "LENVPS_TOKEN") {
		t.Fatalf("%d %s", code, errs)
	}
}
