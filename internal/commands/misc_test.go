package commands_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lenvps/cli/internal/selfupdate"
)

func TestServiceAddAndSet(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.linked(false)
	e.project()
	e.handle("POST /api/v1/projects/"+projID+"/services", func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		src := b["source"].(map[string]any)
		run := b["run"].(map[string]any)
		if b["slug"] != "api" || src["kind"] != "github" || src["repo"] != "shop/api" || src["root_dir"] != "/api" || run["port"] != float64(3000) {
			writeJSON(w, 400, map[string]any{"code": "invalid", "error": "sai", "got": b})
			return
		}
		writeJSON(w, 201, map[string]any{"id": svcID, "slug": "api", "project_id": projID})
	})
	out, errs, code := e.run("", "add", "--repo", "shop/api", "--root-dir", "/api", "--port", "3000")
	if code != 0 || !strings.Contains(out, "Đã chọn làm service mặc định") {
		t.Fatalf("%d %s %s", code, out, errs)
	}
	for _, bad := range [][]string{
		{"add", "--image", "nginx:latest"},
		{"add", "--repo", "shop/api", "--image", "x@sha256:" + strings.Repeat("a", 64)},
		{"add", "--repo", "shop/api", "--root-dir", "../etc"},
		{"add", "--template", "n8n"},
		{"service", "set", "--health-path", "//evil"},
		{"service", "set", "--port", "70000"},
		{"service", "set"},
	} {
		if _, errs, code := e.run("", bad...); code != 2 {
			t.Errorf("%v: %d %s", bad, code, errs)
		}
	}
	e.handle("PATCH /api/v1/services/"+svcID, func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		run := b["run"].(map[string]any)
		if len(b) != 1 || run["memory_mb"] != float64(512) || len(run["start_cmd"].([]any)) != 2 {
			writeJSON(w, 400, map[string]any{"code": "invalid", "error": "chỉ gửi trường đã đổi"})
			return
		}
		writeJSON(w, 200, map[string]any{"id": svcID, "slug": "api"})
	})
	if _, errs, code := e.run("", "service", "set", "--memory", "512", "--start-command", `["node","server.js"]`); code != 0 {
		t.Fatalf("service set: %d %s", code, errs)
	}
}

func TestDomainAndTCP(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.linked(true)
	e.project()
	e.json("POST /api/v1/services/"+svcID+"/domains", 201, map[string]any{"id": "d2", "hostname": "shop.vn", "kind": "custom", "status": "pending",
		"dns": []map[string]string{{"type": "CNAME", "name": "shop.vn", "value": "proxy.lenvps.app"}, {"type": "TXT", "name": "_lenvps.shop.vn", "value": "lenvps-verify=abc"}}})
	out, errs, code := e.run("", "domain", "add", "Shop.VN")
	if code != 0 || !strings.Contains(out, "_lenvps.shop.vn") || !strings.Contains(out, "proxy.lenvps.app") {
		t.Fatalf("%d %s %s", code, out, errs)
	}
	for _, bad := range []string{"x.lenvps.app", "1.2.3.4", "localhost"} {
		if _, _, code := e.run("", "domain", "add", bad); code != 2 {
			t.Errorf("%s phải bị từ chối", bad)
		}
	}
	e.json("PUT /api/v1/services/"+svcID+"/tcp", 200, map[string]any{"enabled": true, "host": "proxy.lenvps.app", "port": 23456})
	if _, errs, code := e.run("", "tcp", "enable"); code != 1 || !strings.Contains(errs, "--yes") {
		t.Fatalf("mở cổng không hỏi: %d %s", code, errs)
	}
	out, _, code = e.run("", "tcp", "enable", "--yes")
	if code != 0 || !strings.Contains(out, "proxy.lenvps.app:23456") {
		t.Fatalf("%d %s", code, out)
	}
}

func TestDoctor(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.json("GET /api/v1/session", 200, map[string]any{"user": map[string]string{"email": "an@gmail.com"}})
	out, errs, code := e.run("", "doctor", "--json")
	if code != 0 || decode(t, out)["ok"] != true {
		t.Fatalf("%d %s %s", code, out, errs)
	}
	// Cấu hình sai: doctor vẫn chạy và báo mục hỏng, thoát mã 1.
	out, _, code = e.run("", "doctor", "--api-url", "http://evil.example")
	if code != 1 || !strings.Contains(out, "✗ địa chỉ API") {
		t.Fatalf("%d %s", code, out)
	}
}

func TestUpgradeWithoutKeyIsHonest(t *testing.T) {
	e := newEnv(t)
	_, errs, code := e.run("", "upgrade", "--check")
	if code != 1 || !strings.Contains(errs, "chưa nhúng khoá công khai") {
		t.Fatalf("%d %s", code, errs)
	}
}

func TestCompletion(t *testing.T) {
	e := newEnv(t)
	for _, sh := range []string{"bash", "zsh", "fish", "powershell"} {
		out, errs, code := e.run("", "completion", sh)
		if code != 0 || !strings.Contains(out, "lenvps") {
			t.Fatalf("%s: %d %s", sh, code, errs)
		}
	}
}

func TestUpgradeCheckWithSignedManifest(t *testing.T) {
	e := newEnv(t)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	old := selfupdate.PublicKeys
	selfupdate.PublicKeys = base64.StdEncoding.EncodeToString(pub)
	defer func() { selfupdate.PublicKeys = old }()
	manifest := []byte(`{"version":"9.9.9","files":[{"os":"linux","arch":"amd64","name":"lenvps-linux-amd64","size":3,"sha256":"` + strings.Repeat("a", 64) + `"}]}`)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, manifest))
	rel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manifest.json":
			w.Write(manifest)
		case "/manifest.json.sig":
			w.Write([]byte(sig))
		}
	}))
	defer rel.Close()
	t.Setenv("LENVPS_RELEASE_URL", rel.URL)
	out, errs, code := e.run("", "upgrade", "--check", "--json")
	if code != 0 || decode(t, out)["latest"] != "9.9.9" || decode(t, out)["updated"] != false {
		t.Fatalf("%d %s %s", code, out, errs)
	}
	sig = base64.StdEncoding.EncodeToString(make([]byte, 64)) // chữ ký sai
	if _, errs, code := e.run("", "upgrade", "--check"); code != 1 || !strings.Contains(errs, "KHÔNG hợp lệ") {
		t.Fatalf("chữ ký sai phải bị từ chối: %d %s", code, errs)
	}
}
