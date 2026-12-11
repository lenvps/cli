package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lenvps/cli/internal/apiurl"
)

func newTestClient(t *testing.T, srv *httptest.Server, token string) *Client {
	t.Helper()
	base, err := apiurl.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	c := New(base, token)
	c.Sleep = func(context.Context, time.Duration) error { return nil }
	return c
}

func TestHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ua := r.UserAgent(); !strings.HasPrefix(ua, "lenvps-cli/") || !strings.Contains(ua, "/") {
			t.Errorf("User-Agent %q", ua)
		}
		if r.Header.Get("Authorization") != "Bearer lvc_x" {
			t.Errorf("Authorization %q", r.Header.Get("Authorization"))
		}
		if r.Method == http.MethodPost && r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("Content-Type %q", r.Header.Get("Content-Type"))
		}
		if r.URL.EscapedPath() != "/api/v1/services/a%2Fb/variables/%2E%2E" {
			t.Errorf("path %q", r.URL.EscapedPath())
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	c := newTestClient(t, srv, "lvc_x")
	var out map[string]bool
	if err := c.Post(context.Background(), Path("services", "a/b", "variables", ".."), nil, &out); err != nil || !out["ok"] {
		t.Fatalf("%v %v", out, err)
	}
}

func TestErrorMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-Id", "req-1")
		switch r.URL.Path {
		case "/api/v1/401":
			w.WriteHeader(401)
			w.Write([]byte(`{"error":"Phiên hết hạn","code":"unauthenticated"}`))
		case "/api/v1/428":
			w.WriteHeader(428)
			w.Write([]byte(`{"error":"Cần đăng nhập lại","code":"reauth_required","reauth_url":"/auth/google/reauth?next=/cli"}`))
		case "/api/v1/428evil":
			w.WriteHeader(428)
			w.Write([]byte(`{"error":"x","code":"reauth_required","reauth_url":"https://evil.example/login"}`))
		case "/api/v1/500":
			w.WriteHeader(500)
			w.Write([]byte(`<html>proxy</html>`))
		case "/api/v1/esc":
			w.WriteHeader(400)
			w.Write([]byte(`{"error":"tên sai\u001b]52;c;AAAA\u0007\u001b[2J","code":"invalid","field":"slug"}`))
		}
	}))
	defer srv.Close()
	c := newTestClient(t, srv, "lvc_x")
	ctx := context.Background()

	err := c.Get(ctx, "/api/v1/401", nil, nil)
	var ae *Error
	if !errors.As(err, &ae) || ae.Status != 401 || !strings.Contains(err.Error(), "lenvps login") {
		t.Fatalf("401: %v", err)
	}
	c.TokenFromEnv = true
	if err := c.Get(ctx, "/api/v1/401", nil, nil); !strings.Contains(err.Error(), "LENVPS_TOKEN") {
		t.Fatalf("401 với LENVPS_TOKEN: %v", err)
	}

	err = c.Get(ctx, "/api/v1/428", nil, nil)
	if !errors.As(err, &ae) || ae.ReauthURL != srv.URL+"/auth/google/reauth?next=/cli" || !strings.Contains(err.Error(), ae.ReauthURL) {
		t.Fatalf("428: %v (%q)", err, ae.ReauthURL)
	}
	err = c.Get(ctx, "/api/v1/428evil", nil, nil)
	if !errors.As(err, &ae) || ae.ReauthURL != "" || strings.Contains(err.Error(), "evil.example") {
		t.Fatalf("428 link lạ phải bị bỏ: %v", err)
	}

	err = c.Get(ctx, "/api/v1/500", nil, nil)
	if !errors.As(err, &ae) || !strings.Contains(err.Error(), "req-1") || strings.Contains(err.Error(), "<html>") {
		t.Fatalf("500: %v", err)
	}

	err = c.Get(ctx, "/api/v1/esc", nil, nil)
	if strings.ContainsAny(err.Error(), "\x1b\x07") || !strings.Contains(err.Error(), "trường slug") {
		t.Fatalf("lỗi chứa escape: %q", err.Error())
	}
	if !errors.Is(err, &Error{Code: "invalid"}) {
		t.Fatal("errors.Is theo code không khớp")
	}
}

func TestRetryAfter429(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) <= 2 {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(429)
			w.Write([]byte(`{"error":"Gọi quá nhanh","code":"rate_limited"}`))
			return
		}
		w.Write([]byte(`{"items":[]}`))
	}))
	defer srv.Close()
	c := newTestClient(t, srv, "")
	var waits []time.Duration
	c.Sleep = func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }
	var notes []string
	c.Notify = func(s string) { notes = append(notes, s) }
	if err := c.Get(context.Background(), "/api/v1/x", nil, &List[Workspace]{}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 || len(waits) != 2 || waits[0] != 7*time.Second || len(notes) != 2 || !strings.Contains(notes[0], "7 giây") {
		t.Fatalf("calls=%d waits=%v notes=%v", calls.Load(), waits, notes)
	}
}

func TestRetryAfterTooLong(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(429)
	}))
	defer srv.Close()
	c := newTestClient(t, srv, "")
	c.Sleep = func(context.Context, time.Duration) error { t.Fatal("không được chờ 1 giờ"); return nil }
	err := c.Get(context.Background(), "/api/v1/x", nil, nil)
	var ae *Error
	if !errors.As(err, &ae) || ae.Status != 429 || !strings.Contains(err.Error(), "3600 giây") {
		t.Fatalf("%v", err)
	}
}

func TestRetryAfterDate(t *testing.T) {
	now := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	if d := retryAfter(now.Add(30*time.Second).Format(http.TimeFormat), now); d != 30*time.Second {
		t.Fatalf("%v", d)
	}
	if d := retryAfter("rác", now); d != 2*time.Second {
		t.Fatalf("%v", d)
	}
}

func TestRedirectToOtherHostRefused(t *testing.T) {
	var leaked atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked.Store(true)
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/same" {
			http.Redirect(w, r, "/api/v1/target", http.StatusFound)
			return
		}
		if r.URL.Path == "/api/v1/target" {
			w.Write([]byte(`{"ok":true}`))
			return
		}
		http.Redirect(w, r, other.URL+"/steal", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	c := newTestClient(t, srv, "lvc_secret")

	err := c.Post(context.Background(), "/api/v1/x", map[string]string{"a": "b"}, nil)
	var re *RedirectError
	if !errors.As(err, &re) || leaked.Load() {
		t.Fatalf("chuyển hướng sang host khác phải bị chặn: %v leaked=%v", err, leaked.Load())
	}
	// 127.0.0.1 và localhost là hai origin khác nhau: cũng bị chặn.
	u, _ := url.Parse(other.URL)
	if !strings.Contains(err.Error(), u.Host) {
		t.Fatalf("thông báo thiếu host đích: %v", err)
	}
	var out map[string]bool
	if err := c.Get(context.Background(), "/api/v1/same", nil, &out); err != nil || !out["ok"] {
		t.Fatalf("chuyển hướng cùng host phải được theo: %v", err)
	}
}

func TestListAllFollowsCursor(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("limit") != "100" {
			t.Errorf("limit %q", r.URL.Query().Get("limit"))
		}
		switch r.URL.Query().Get("cursor") {
		case "":
			w.Write([]byte(`{"items":[{"id":"1"}],"next_cursor":"c2"}`))
		case "c2":
			w.Write([]byte(`{"items":[{"id":"2"}],"next_cursor":""}`))
		}
	}))
	defer srv.Close()
	c := newTestClient(t, srv, "")
	ws, err := ListAll[Workspace](context.Background(), c, Path("workspaces"), nil)
	if err != nil || len(ws) != 2 || ws[1].ID != "2" {
		t.Fatalf("%v %v", ws, err)
	}
}
