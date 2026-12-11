package commands_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func varsServer(e *env) {
	e.login("")
	e.linked(true)
	e.project()
	e.handle("PUT /api/v1/services/"+svcID+"/variables/{key}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(204)
	})
	e.json("GET /api/v1/services/"+svcID+"/variables", 200, map[string]any{"items": []map[string]string{
		{"key": "API_KEY", "updated_at": "2026-12-10T08:00:00Z", "updated_by": "u1"},
		{"key": "EVIL", "updated_at": "2026-12-10T08:00:00Z", "updated_by": "u1"},
	}})
	e.json("POST /api/v1/services/"+svcID+"/variables/reveal", 200, map[string]any{"values": map[string]string{"API_KEY": "abc123", "EVIL": "x\x1b[2J\ny"}})
}

func TestVariablesSetReadsStdin(t *testing.T) {
	e := newEnv(t)
	varsServer(e)
	out, errs, code := e.run("s3cr3t-value\n", "variables", "set", "API_KEY")
	if code != 0 {
		t.Fatalf("%d %s", code, errs)
	}
	r := e.requests("PUT", "/api/v1/services/"+svcID+"/variables/API_KEY")
	if len(r) != 1 {
		t.Fatalf("%+v", e.reqs)
	}
	var body map[string]string
	json.Unmarshal(r[0].Body, &body)
	if body["value"] != "s3cr3t-value" || body["environment_id"] != prodID || r[0].ContentType != "application/json" {
		t.Fatalf("body %s", r[0].Body)
	}
	if strings.Contains(out+errs, "s3cr3t-value") || strings.Contains(errs, "lịch sử shell") {
		t.Fatalf("giá trị bị in ra hoặc cảnh báo sai chỗ:\n%s\n%s", out, errs)
	}
}

func TestVariablesSetInlineWarns(t *testing.T) {
	e := newEnv(t)
	varsServer(e)
	_, errs, code := e.run("", "variables", "set", "NODE_ENV=production", "LOG_LEVEL=info")
	if code != 0 || !strings.Contains(errs, "lịch sử shell") || len(e.requests("PUT", "/api/v1/services/"+svcID+"/variables/LOG_LEVEL")) != 1 {
		t.Fatalf("%d %s", code, errs)
	}
}

func TestVariablesSetValidatesBeforeCalling(t *testing.T) {
	e := newEnv(t)
	varsServer(e)
	for _, args := range [][]string{{"variables", "set", "bad-key"}, {"variables", "set", "A=1", "LENVPS_X=2"}, {"variables", "set", "A=1", "oops"}} {
		_, errs, code := e.run("", args...)
		if code != 2 || strings.Contains(errs, "oops") {
			t.Fatalf("%v: %d %s", args, code, errs)
		}
	}
	if _, errs, code := e.run("", "variables", "set", "EMPTY"); code != 1 || !strings.Contains(errs, "rỗng") {
		t.Fatalf("stdin rỗng: %d %s", code, errs)
	}
	if n := len(e.requests("PUT", "/api/v1/services/"+svcID+"/variables/A")); n != 0 {
		t.Fatalf("đã đặt %d biến dù input sai", n)
	}
}

func TestVariablesListOnlyNames(t *testing.T) {
	e := newEnv(t)
	varsServer(e)
	out, _, code := e.run("", "variables")
	if code != 0 || !strings.Contains(out, "API_KEY") || strings.Contains(out, "abc123") || len(e.requests("POST", "/api/v1/services/"+svcID+"/variables/reveal")) != 0 {
		t.Fatalf("%d %s", code, out)
	}
	// --values ra pipe (không phải terminal) mà không có --yes: dừng, không gọi reveal.
	if _, errs, code := e.run("", "variables", "--values"); code != 1 || !strings.Contains(errs, "--yes") {
		t.Fatalf("%d %s", code, errs)
	}
	out, errs, code := e.run("", "variables", "--values", "--yes")
	if code != 0 || !strings.Contains(out, "API_KEY=abc123") || !strings.Contains(out, `EVIL="x\x1b[2J\ny"`) || strings.Contains(out, "\x1b") {
		t.Fatalf("%d %q", code, out)
	}
	if !strings.Contains(errs, "GIÁ TRỊ BÍ MẬT") {
		t.Fatalf("thiếu cảnh báo: %s", errs)
	}
	var body map[string]any
	json.Unmarshal(e.requests("POST", "/api/v1/services/"+svcID+"/variables/reveal")[0].Body, &body)
	if body["environment_id"] != prodID || len(body["keys"].([]any)) != 2 {
		t.Fatalf("reveal body %v", body)
	}
}

func TestVariablesImport(t *testing.T) {
	e := newEnv(t)
	varsServer(e)
	e.json("POST /api/v1/services/"+svcID+"/variables/import", 200, map[string]any{"keys": []string{"A", "B"}})
	p := filepath.Join(e.cwd, ".env")
	os.WriteFile(p, []byte("A=1\nB=$(rm -rf ~)\n"), 0o600)
	out, errs, code := e.run("", "variables", "import", p, "--json")
	if code != 0 || len(decode(t, out)["keys"].([]any)) != 2 {
		t.Fatalf("%d %s %s", code, out, errs)
	}
	var body map[string]string
	json.Unmarshal(e.requests("POST", "/api/v1/services/"+svcID+"/variables/import")[0].Body, &body)
	if body["dotenv"] != "A=1\nB=$(rm -rf ~)\n" {
		t.Fatalf("file .env phải gửi nguyên văn: %q", body["dotenv"])
	}
}
