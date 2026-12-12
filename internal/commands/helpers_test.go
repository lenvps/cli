package commands_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/commands"
	"github.com/lenvps/cli/internal/credentials"
	"github.com/zalando/go-keyring"
)

// ID giả dùng chung trong test.
const (
	wsID   = "11111111-1111-4111-8111-111111111111"
	projID = "22222222-2222-4222-8222-222222222222"
	prodID = "33333333-3333-4333-8333-333333333333"
	stgID  = "44444444-4444-4444-8444-444444444444"
	svcID  = "55555555-5555-4555-8555-555555555555"
	depID  = "66666666-6666-4666-8666-666666666666"
	tokID  = "77777777-7777-4777-8777-777777777777"
)

var (
	cliToken  = "lvc_" + strings.Repeat("A", 43)
	projToken = "lvp_" + strings.Repeat("B", 43)
	oldToken  = "lvc_" + strings.Repeat("C", 43) // token cũ của máy này khi đăng nhập lại
)

type request struct {
	Method, Path, Query, Auth, ContentType string
	Body                                   []byte
}

// env là một lần chạy CLI với API giả, thư mục làm việc và thư mục cấu hình riêng.
type env struct {
	t        *testing.T
	srv      *httptest.Server
	mux      *http.ServeMux
	cwd      string
	cfg      string
	mu       sync.Mutex
	handlers map[string]http.HandlerFunc
	reqs     []request
	opened   []string
	sleeps   []time.Duration
}

func newEnv(t *testing.T) *env {
	t.Helper()
	keyring.MockInit()
	e := &env{t: t, mux: http.NewServeMux(), cwd: t.TempDir(), cfg: filepath.Join(t.TempDir(), "cfg")}
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		e.mu.Lock()
		e.reqs = append(e.reqs, request{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"), r.Header.Get("Content-Type"), body})
		e.mu.Unlock()
		r.Body = io.NopCloser(bytes.NewReader(body))
		e.mux.ServeHTTP(w, r)
	}))
	t.Cleanup(e.srv.Close)
	t.Setenv("LENVPS_CONFIG_DIR", e.cfg)
	t.Setenv("LENVPS_API_URL", e.srv.URL)
	for _, k := range []string{"LENVPS_TOKEN", "LENVPS_PROJECT", "LENVPS_ENVIRONMENT", "LENVPS_SERVICE", "LENVPS_WORKSPACE", "LENVPS_NO_KEYRING"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	return e
}

// handle gắn handler theo mẫu của ServeMux ("GET /api/v1/workspaces"); gắn lại thì thay handler cũ.
func (e *env) handle(pattern string, h http.HandlerFunc) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handlers == nil {
		e.handlers = map[string]http.HandlerFunc{}
	}
	if _, ok := e.handlers[pattern]; !ok {
		e.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			e.mu.Lock()
			cur := e.handlers[pattern]
			e.mu.Unlock()
			cur(w, r)
		})
	}
	e.handlers[pattern] = h
}

// json gắn handler trả JSON cố định.
func (e *env) json(pattern string, status int, body any) {
	e.handle(pattern, func(w http.ResponseWriter, r *http.Request) { writeJSON(w, status, body) })
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Request-Id", "req-test")
	w.WriteHeader(status)
	if body != nil {
		json.NewEncoder(w).Encode(body)
	}
}

// login lưu sẵn token CLI vào kho khoá giả.
func (e *env) login(tokenID string) {
	e.t.Helper()
	s := &credentials.Store{Dir: e.cfg, Getenv: os.Getenv}
	if _, err := s.Save(e.srv.URL, credentials.Credential{Token: cliToken, TokenID: tokenID, ExpiresAt: time.Now().Add(24 * time.Hour)}); err != nil {
		e.t.Fatal(err)
	}
}

// run chạy CLI và trả stdout, stderr, mã thoát. Mọi đầu ra được kiểm không chứa token.
func (e *env) run(stdin string, args ...string) (string, string, int) {
	e.t.Helper()
	return e.runCtx(context.Background(), stdin, args...)
}

// runCtx như run, với ctx do test huỷ được (giả Ctrl-C).
func (e *env) runCtx(ctx context.Context, stdin string, args ...string) (string, string, int) {
	e.t.Helper()
	var out, errb bytes.Buffer
	a := app.New(ctx, strings.NewReader(stdin), &out, &errb)
	a.Cwd = e.cwd
	a.OpenBrowser = func(u string) error { e.opened = append(e.opened, u); return nil }
	a.Sleep = func(_ context.Context, d time.Duration) error { e.sleeps = append(e.sleeps, d); return nil }
	code := commands.Execute(a, args)
	for _, tok := range []string{cliToken, projToken, oldToken, "dev-secret-code"} {
		if strings.Contains(out.String(), tok) || strings.Contains(errb.String(), tok) {
			e.t.Fatalf("%v: token/bí mật lộ ra đầu ra:\n%s\n%s", args, out.String(), errb.String())
		}
	}
	return out.String(), errb.String(), code
}

// requests trả các request tới path.
func (e *env) requests(method, path string) []request {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []request
	for _, r := range e.reqs {
		if r.Method == method && r.Path == path {
			out = append(out, r)
		}
	}
	return out
}

// linked ghi sẵn file link cho thư mục làm việc.
func (e *env) linked(service bool) {
	e.t.Helper()
	l := map[string]string{"workspace_id": wsID, "project_id": projID, "environment_id": prodID}
	if service {
		l["service_id"] = svcID
	}
	b, _ := json.Marshal(l)
	os.MkdirAll(filepath.Join(e.cwd, ".lenvps"), 0o755)
	if err := os.WriteFile(filepath.Join(e.cwd, ".lenvps", "project.json"), b, 0o644); err != nil {
		e.t.Fatal(err)
	}
}

// project mô phỏng một project có hai môi trường và một service.
func (e *env) project() {
	e.json("GET /api/v1/workspaces", 200, map[string]any{"items": []map[string]any{{"id": wsID, "name": "Cá nhân", "role": "owner", "status": "active"}}})
	e.json("GET /api/v1/workspaces/"+wsID+"/projects", 200, map[string]any{"items": []map[string]any{{"id": projID, "workspace_id": wsID, "slug": "shop", "name": "Shop", "code": "k3f9"}}})
	e.json("GET /api/v1/projects/"+projID, 200, map[string]any{"id": projID, "workspace_id": wsID, "slug": "shop", "name": "Shop", "code": "k3f9"})
	e.json("GET /api/v1/projects/"+projID+"/environments", 200, map[string]any{"items": []map[string]any{
		{"id": prodID, "project_id": projID, "slug": "production", "branch": "main", "is_production": true},
		{"id": stgID, "project_id": projID, "slug": "staging", "branch": "dev", "is_production": false},
	}})
	e.json("GET /api/v1/projects/"+projID+"/services", 200, map[string]any{"items": []map[string]any{
		{"id": svcID, "project_id": projID, "workspace_id": wsID, "slug": "api", "name": "API", "source": map[string]any{"kind": "github", "repo": "shop/api"}},
	}})
}

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("stdout không phải JSON: %v\n%s", err, s)
	}
	return m
}
