package commands_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinkAndUnlink(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.project()
	os.WriteFile(filepath.Join(e.cwd, ".gitignore"), []byte("node_modules/"), 0o644)

	out, errs, code := e.run("", "link", "--project", "shop", "--environment", "staging", "--service", "api")
	if code != 0 {
		t.Fatalf("%d %s", code, errs)
	}
	if !strings.Contains(out, "project shop") || !strings.Contains(out, "môi trường staging") || !strings.Contains(out, ".gitignore") {
		t.Fatalf("%s", out)
	}
	raw, err := os.ReadFile(filepath.Join(e.cwd, ".lenvps", "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	var l map[string]string
	json.Unmarshal(raw, &l)
	want := map[string]string{"workspace_id": wsID, "project_id": projID, "environment_id": stgID, "service_id": svcID}
	if len(l) != len(want) {
		t.Fatalf("file link có trường lạ: %s", raw)
	}
	for k, v := range want {
		if l[k] != v {
			t.Fatalf("%s = %q, muốn %q (%s)", k, l[k], v, raw)
		}
	}
	gi, _ := os.ReadFile(filepath.Join(e.cwd, ".gitignore"))
	if string(gi) != "node_modules/\n.lenvps/\n" {
		t.Fatalf(".gitignore = %q", gi)
	}

	// Thư mục con dùng được link của thư mục cha.
	sub := filepath.Join(e.cwd, "web")
	os.Mkdir(sub, 0o755)
	e.json("GET /api/v1/services/"+svcID+"/deployments", 200, map[string]any{"items": []any{}})
	old := e.cwd
	e.cwd = sub
	if _, errs, code := e.run("", "deployments"); code != 0 {
		t.Fatalf("thư mục con: %d %s", code, errs)
	}
	r := e.requests("GET", "/api/v1/services/"+svcID+"/deployments")
	if len(r) != 1 || !strings.Contains(r[0].Query, "environment_id="+stgID) {
		t.Fatalf("%+v", r)
	}
	e.cwd = old

	out, _, code = e.run("", "unlink", "--json")
	if code != 0 || decode(t, out)["unlinked"] != true {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(e.cwd, ".lenvps")); !os.IsNotExist(err) {
		t.Fatal(".lenvps vẫn còn")
	}
	if _, errs, code := e.run("", "deployments"); code != 1 || !strings.Contains(errs, "lenvps link") {
		t.Fatalf("chưa link mà không báo: %d %s", code, errs)
	}
}

func TestLinkRejectsBadIDFromServer(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.project()
	e.json("GET /api/v1/projects/"+projID, 200, map[string]any{"id": projID, "workspace_id": "../../etc", "slug": "shop"})
	_, errs, code := e.run("", "link", "--project", projID)
	if code != 1 || !strings.Contains(errs, "không hợp lệ") {
		t.Fatalf("%d %s", code, errs)
	}
	if _, err := os.Stat(filepath.Join(e.cwd, ".lenvps", "project.json")); err == nil {
		t.Fatal("đã ghi file link với ID sai")
	}
}

func TestInitCreatesAndLinks(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.project()
	e.handle("POST /api/v1/workspaces/"+wsID+"/projects", func(w http.ResponseWriter, r *http.Request) {
		var b map[string]string
		json.NewDecoder(r.Body).Decode(&b)
		if b["slug"] != "cua-hang-an" || b["name"] != "Cửa hàng An" || r.Header.Get("Content-Type") != "application/json" {
			writeJSON(w, 400, map[string]string{"code": "invalid", "error": "sai"})
			return
		}
		writeJSON(w, 201, map[string]any{"id": projID, "workspace_id": wsID, "slug": b["slug"], "name": b["name"]})
	})
	out, errs, code := e.run("", "init", "Cửa hàng An", "--json")
	if code != 0 {
		t.Fatalf("%d %s", code, errs)
	}
	m := decode(t, out)
	if m["project"].(map[string]any)["slug"] != "cua-hang-an" || m["environment"].(map[string]any)["id"] != prodID {
		t.Fatalf("%s", out)
	}
	if _, err := os.Stat(filepath.Join(e.cwd, ".lenvps", "project.json")); err != nil {
		t.Fatal("init chưa gắn thư mục")
	}
}

func TestJSONOutputShapes(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.linked(true)
	e.project()
	e.json("GET /api/v1/services/"+svcID+"/deployments", 200, map[string]any{"items": []map[string]any{
		{"id": depID, "service_id": svcID, "environment_id": prodID, "status": "active", "commit": strings.Repeat("a", 40), "trigger": "manual", "created_at": "2026-12-10T08:00:00Z", "finished_at": nil},
	}})
	e.json("GET /api/v1/services/"+svcID+"/domains", 200, map[string]any{"items": []map[string]any{
		{"id": "d1", "hostname": "api-shop-k3f9.lenvps.app", "kind": "generated", "status": "active"},
	}})

	out, _, code := e.run("", "workspace", "list", "--json")
	items := decode(t, out)["items"].([]any)
	if code != 0 || len(items) != 1 || items[0].(map[string]any)["id"] != wsID || items[0].(map[string]any)["role"] != "owner" {
		t.Fatalf("workspace list: %s", out)
	}
	out, _, _ = e.run("", "deployments", "--json")
	d := decode(t, out)["items"].([]any)[0].(map[string]any)
	for _, k := range []string{"id", "service_id", "environment_id", "status", "commit", "trigger", "created_at", "finished_at"} {
		if _, ok := d[k]; !ok {
			t.Fatalf("deployment thiếu %s: %s", k, out)
		}
	}
	out, _, _ = e.run("", "status", "--json")
	st := decode(t, out)
	svc := st["services"].([]any)[0].(map[string]any)
	if st["project"].(map[string]any)["id"] != projID || st["environment"].(map[string]any)["slug"] != "production" ||
		svc["latest_deployment"].(map[string]any)["id"] != depID || len(svc["domains"].([]any)) != 1 {
		t.Fatalf("status: %s", out)
	}
	out, _, _ = e.run("", "version", "--json")
	if v := decode(t, out); v["version"] == nil || v["os"] == nil {
		t.Fatalf("version: %s", out)
	}
}

// open dùng route thật của web-client; workspace_id lấy từ máy chủ.
func TestOpenURLs(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.linked(true)
	e.project()
	base := e.srv.URL + "/w/" + wsID + "/p/" + projID
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"open"}, base + "?env=" + prodID},
		{[]string{"open", "-e", "staging"}, base + "?env=" + stgID},
		{[]string{"open", "--service", "api"}, base + "/s/" + svcID + "?env=" + prodID},
		{[]string{"open", "--project", projID, "--environment", prodID, "-s", svcID}, base + "/s/" + svcID + "?env=" + prodID},
	} {
		out, errs, code := e.run("", append(tc.args, "--json")...)
		if code != 0 || decode(t, out)["url"] != tc.want {
			t.Fatalf("%v: %d %s %s", tc.args, code, out, errs)
		}
	}
	e.opened = nil
	if out, _, code := e.run("", "open"); code != 0 || len(e.opened) != 1 || e.opened[0] != base+"?env="+prodID || !strings.Contains(out, base) {
		t.Fatalf("%d %v %s", code, e.opened, out)
	}
	e.json("GET /api/v1/projects/"+projID, 200, map[string]any{"id": projID, "workspace_id": "../../x", "slug": "shop"})
	e.opened = nil
	if _, errs, code := e.run("", "open"); code != 1 || len(e.opened) != 0 || !strings.Contains(errs, "sai định dạng") {
		t.Fatalf("%d %v %s", code, e.opened, errs)
	}
}

func TestServerStringsAreSanitized(t *testing.T) {
	e := newEnv(t)
	e.login("")
	evil := "Shop\x1b]8;;https://evil.example\x1b\\bấm\x1b]8;;\x1b\\\x1b]52;c;cm0gLXJmIH4=\x07\x1b[2J\rGIẢ\u202e"
	e.json("GET /api/v1/workspaces", 200, map[string]any{"items": []map[string]string{{"id": wsID, "name": evil, "role": "owner", "status": "active"}}})
	out, _, code := e.run("", "workspace", "list")
	if code != 0 || strings.ContainsAny(out, "\x1b\x07\r\u202e") || !strings.Contains(out, "Shopbấm GIẢ") {
		t.Fatalf("%q", out)
	}
	out, _, _ = e.run("", "workspace", "list", "--json")
	if strings.ContainsAny(out, "\x1b\x07\u202e") {
		t.Fatalf("JSON còn ký tự điều khiển thô: %q", out)
	}
	if decode(t, out)["items"].([]any)[0].(map[string]any)["name"] != evil {
		t.Fatal("JSON phải giữ nguyên giá trị (đã escape)")
	}
}
