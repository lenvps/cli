package commands_test

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lenvps/cli/internal/credentials"
)

// deviceServer mô phỏng POST /cli/device và chuỗi trả lời của POST /cli/token.
func deviceServer(e *env, verificationURL string, answers []func(w http.ResponseWriter)) *atomic.Int32 {
	var polls atomic.Int32
	e.handle("POST /api/v1/cli/device", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["client_os"] == "" || body["client_version"] == "" {
			writeJSON(w, 400, map[string]string{"code": "invalid"})
			return
		}
		writeJSON(w, 200, map[string]any{"device_code": "dev-secret-code", "user_code": "WDJB-MJHT", "verification_url": verificationURL, "expires_in": 600, "interval": 5})
	})
	e.handle("POST /api/v1/cli/token", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if body["device_code"] != "dev-secret-code" || r.Header.Get("Authorization") != "" {
			writeJSON(w, 400, map[string]string{"code": "invalid"})
			return
		}
		i := int(polls.Add(1)) - 1
		answers[min(i, len(answers)-1)](w)
	})
	return &polls
}

func pending(code string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) { writeJSON(w, 400, map[string]string{"code": code, "error": "x"}) }
}

func granted(id string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		writeJSON(w, 200, map[string]any{"token": cliToken, "id": id, "expires_at": time.Now().Add(30 * 24 * time.Hour).UTC().Format(time.RFC3339)})
	}
}

func TestLoginDeviceFlow(t *testing.T) {
	e := newEnv(t)
	polls := deviceServer(e, e.srv.URL+"/cli", []func(http.ResponseWriter){
		pending("authorization_pending"), pending("slow_down"), pending("authorization_pending"), granted(tokID),
	})
	e.json("GET /api/v1/session", 200, map[string]any{"user": map[string]string{"id": "u1", "email": "an@gmail.com", "name": "An"}, "csrf_token": "csrf-should-not-print", "workspaces": []any{}})

	out, errs, code := e.run("", "login", "--json")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	if polls.Load() != 4 {
		t.Fatalf("poll %d lần, muốn 4", polls.Load())
	}
	// Nhịp 5 giây; sau slow_down giãn thêm 5 giây cho mọi lần sau (RFC 8628).
	want := []time.Duration{5 * time.Second, 5 * time.Second, 10 * time.Second, 10 * time.Second}
	if len(e.sleeps) != len(want) {
		t.Fatalf("sleeps %v", e.sleeps)
	}
	for i := range want {
		if e.sleeps[i] != want[i] {
			t.Fatalf("sleeps %v, muốn %v", e.sleeps, want)
		}
	}
	if !strings.Contains(errs, "WDJB-MJHT") || !strings.Contains(errs, e.srv.URL+"/cli") {
		t.Fatalf("thiếu mã hay link trên stderr:\n%s", errs)
	}
	if len(e.opened) != 1 || e.opened[0] != e.srv.URL+"/cli" {
		t.Fatalf("mở trình duyệt %v", e.opened)
	}
	m := decode(t, out)
	if m["storage"] != "keyring" || m["user"].(map[string]any)["email"] != "an@gmail.com" || strings.Contains(out, "csrf") || strings.Contains(out, "token\":") {
		t.Fatalf("JSON login sai: %s", out)
	}
	s := &credentials.Store{Dir: e.cfg, Getenv: os.Getenv}
	c, src, err := s.Load(e.srv.URL)
	if err != nil || src != credentials.SourceKeyring || c.Token != cliToken || c.TokenID != tokID {
		t.Fatalf("token chưa lưu đúng: %v %v", src, err)
	}
	if r := e.requests("GET", "/api/v1/session"); len(r) != 1 || r[0].Auth != "Bearer "+cliToken {
		t.Fatalf("session gọi sai: %+v", r)
	}
	if len(e.requests("GET", "/api/v1/me/tokens")) != 0 {
		t.Fatal("không có token cũ mà vẫn đi tìm để thu hồi")
	}
}

func TestLoginExpiredAndDenied(t *testing.T) {
	for code, msg := range map[string]string{"expired_token": "hết hạn", "access_denied": "từ chối"} {
		t.Run(code, func(t *testing.T) {
			e := newEnv(t)
			deviceServer(e, "/cli", []func(http.ResponseWriter){pending("authorization_pending"), pending(code)})
			_, errs, exit := e.run("", "login", "--no-browser")
			if exit != 1 || !strings.Contains(errs, msg) {
				t.Fatalf("exit %d: %s", exit, errs)
			}
			if len(e.opened) != 0 {
				t.Fatal("--no-browser mà vẫn mở trình duyệt")
			}
			s := &credentials.Store{Dir: e.cfg, Getenv: os.Getenv}
			if _, _, err := s.Load(e.srv.URL); err == nil {
				t.Fatal("không được lưu token khi đăng nhập hỏng")
			}
		})
	}
}

func TestLoginForeignVerificationURLNotOpened(t *testing.T) {
	e := newEnv(t)
	deviceServer(e, "https://evil.example/cli", []func(http.ResponseWriter){granted("")})
	e.json("GET /api/v1/session", 200, map[string]any{"user": map[string]string{"email": "an@gmail.com"}})
	_, errs, code := e.run("", "login")
	if code != 0 {
		t.Fatalf("exit %d %s", code, errs)
	}
	if len(e.opened) != 1 || e.opened[0] != e.srv.URL+"/cli" || strings.Contains(errs, "evil.example/cli\n") {
		t.Fatalf("link lạ bị mở hoặc in: %v\n%s", e.opened, errs)
	}
}

func TestLoginRejectsBadUserCode(t *testing.T) {
	e := newEnv(t)
	e.json("POST /api/v1/cli/device", 200, map[string]any{"device_code": "d", "user_code": "\x1b]52;c;AAAA\x07", "verification_url": "/cli", "expires_in": 600, "interval": 5})
	_, errs, code := e.run("", "login")
	if code != 1 || strings.Contains(errs, "\x1b") {
		t.Fatalf("exit %d %q", code, errs)
	}
}

const oldTokID = "99999999-9999-4999-8999-999999999999"

// reloginServer: device flow cấp cliToken; /me/tokens đánh dấu current theo Bearer như máy chủ thật.
func reloginServer(e *env) {
	deviceServer(e, e.srv.URL+"/cli", []func(http.ResponseWriter){granted("")})
	e.json("GET /api/v1/session", 200, map[string]any{"user": map[string]string{"id": "u1", "email": "an@gmail.com", "name": "An"}})
	e.handle("GET /api/v1/me/tokens", func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		writeJSON(w, 200, map[string]any{"items": []map[string]any{
			{"id": oldTokID, "current": auth == "Bearer "+oldToken},
			{"id": tokID, "current": auth == "Bearer "+cliToken},
		}})
	})
}

func saveToken(e *env, tok string, expires time.Time) {
	e.t.Helper()
	s := &credentials.Store{Dir: e.cfg, Getenv: os.Getenv}
	if _, err := s.Save(e.srv.URL, credentials.Credential{Token: tok, ExpiresAt: expires}); err != nil {
		e.t.Fatal(err)
	}
}

func storedIs(e *env, tok string) bool {
	c, _, err := (&credentials.Store{Dir: e.cfg, Getenv: os.Getenv}).Load(e.srv.URL)
	return err == nil && c.Token == tok
}

// Đăng nhập lại: lưu token mới trước, rồi token cũ tự thu hồi chính nó; token mới không bị đụng.
func TestLoginRevokesOldToken(t *testing.T) {
	e := newEnv(t)
	reloginServer(e)
	saveToken(e, oldToken, time.Now().Add(24*time.Hour))
	var savedFirst atomic.Bool
	e.handle("DELETE /api/v1/me/tokens/{id}", func(w http.ResponseWriter, r *http.Request) {
		savedFirst.Store(storedIs(e, cliToken))
		w.WriteHeader(204)
	})
	out, errs, code := e.run("", "login", "--json")
	if code != 0 || strings.Contains(errs, "Cảnh báo") || decode(t, out)["old_token_revoke_error"] != nil {
		t.Fatalf("%d %s %s", code, out, errs)
	}
	d := e.requests("DELETE", "/api/v1/me/tokens/"+oldTokID)
	if len(d) != 1 || d[0].Auth != "Bearer "+oldToken || !savedFirst.Load() {
		t.Fatalf("thu hồi token cũ sai: %+v, lưu token mới trước: %v", d, savedFirst.Load())
	}
	if len(e.requests("DELETE", "/api/v1/me/tokens/"+tokID)) != 0 || !storedIs(e, cliToken) {
		t.Fatal("token mới bị thu hồi hoặc không được lưu")
	}
}

func TestLoginOldTokenProblemsAreNotFatal(t *testing.T) {
	cases := map[string]struct {
		old     string
		expires time.Time
		setup   func(e *env)
		warn    string // rỗng: bỏ qua lặng lẽ
		calls   bool   // có gọi /me/tokens không
	}{
		"hết hạn":         {oldToken, time.Now().Add(-time.Hour), nil, "", false},
		"trùng token mới": {cliToken, time.Now().Add(time.Hour), nil, "", false},
		"401": {oldToken, time.Now().Add(time.Hour), func(e *env) {
			e.json("GET /api/v1/me/tokens", 401, map[string]string{"code": "unauthenticated"})
		}, "", true},
		"404": {oldToken, time.Now().Add(time.Hour), func(e *env) {
			e.json("GET /api/v1/me/tokens", 404, map[string]string{"code": "not_found"})
		}, "", true},
		"mạng": {oldToken, time.Now().Add(time.Hour), func(e *env) {
			e.handle("GET /api/v1/me/tokens", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
		}, "không kết nối được", true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			reloginServer(e)
			if tc.setup != nil {
				tc.setup(e)
			}
			e.handle("DELETE /api/v1/me/tokens/{id}", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
			saveToken(e, tc.old, tc.expires)
			out, errs, code := e.run("", "login", "--json")
			m := decode(t, out)
			if code != 0 || !storedIs(e, cliToken) || len(e.requests("DELETE", "/api/v1/me/tokens/"+tokID)) != 0 {
				t.Fatalf("%d %s %s", code, out, errs)
			}
			if got := len(e.requests("GET", "/api/v1/me/tokens")) > 0; got != tc.calls {
				t.Fatalf("gọi /me/tokens: %v, muốn %v", got, tc.calls)
			}
			if tc.warn == "" {
				if strings.Contains(errs, "Cảnh báo") || m["old_token_revoke_error"] != nil {
					t.Fatalf("không được cảnh báo: %s %s", out, errs)
				}
				return
			}
			if !strings.Contains(errs, "Cảnh báo: chưa thu hồi được token cũ") || !strings.Contains(m["old_token_revoke_error"].(string), tc.warn) {
				t.Fatalf("thiếu cảnh báo: %s %s", out, errs)
			}
		})
	}
}
