package commands_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func deployServer(e *env, final string) {
	e.login("")
	e.linked(true)
	e.project()
	e.handle("POST /api/v1/services/"+svcID+"/deployments", func(w http.ResponseWriter, r *http.Request) {
		var b map[string]string
		json.NewDecoder(r.Body).Decode(&b)
		if b["environment_id"] != prodID {
			writeJSON(w, 400, map[string]string{"code": "invalid", "field": "environment_id"})
			return
		}
		writeJSON(w, 202, map[string]any{"id": depID, "service_id": svcID, "environment_id": prodID, "status": "queued", "commit": b["commit"]})
	})
	var n atomic.Int32
	e.handle("GET /api/v1/deployments/"+depID, func(w http.ResponseWriter, r *http.Request) {
		status := []string{"building", "deploying", final}[min(int(n.Add(1))-1, 2)]
		writeJSON(w, 200, map[string]any{"id": depID, "service_id": svcID, "environment_id": prodID, "status": status})
	})
}

func TestDeployWaitSuccess(t *testing.T) {
	e := newEnv(t)
	deployServer(e, "active")
	out, errs, code := e.run("", "deploy", "--wait", "--commit", strings.Repeat("a", 40))
	if code != 0 || !strings.Contains(out, "đang chạy") || !strings.Contains(errs, "đang build") {
		t.Fatalf("%d\n%s\n%s", code, out, errs)
	}
	var b map[string]string
	json.Unmarshal(e.requests("POST", "/api/v1/services/"+svcID+"/deployments")[0].Body, &b)
	if b["commit"] != strings.Repeat("a", 40) {
		t.Fatalf("%v", b)
	}
}

func TestDeployWaitFailureExitsNonZero(t *testing.T) {
	e := newEnv(t)
	deployServer(e, "failed")
	out, errs, code := e.run("", "deploy", "--wait", "--json")
	if code != 1 || !strings.Contains(errs, "hỏng") {
		t.Fatalf("%d %s", code, errs)
	}
	if decode(t, out)["status"] != "failed" {
		t.Fatalf("JSON cuối phải là deployment đã dừng: %s", out)
	}
}

func TestRollbackAndCancelPickRightDeployment(t *testing.T) {
	e := newEnv(t)
	e.login("")
	e.linked(true)
	e.project()
	old := "88888888-8888-4888-8888-888888888888"
	e.json("GET /api/v1/services/"+svcID+"/deployments", 200, map[string]any{"items": []map[string]any{
		{"id": old, "status": "superseded", "created_at": "2026-12-09T08:00:00Z"},
		{"id": depID, "status": "active", "created_at": "2026-12-10T08:00:00Z"},
		{"id": tokID, "status": "building", "created_at": "2026-12-11T08:00:00Z"},
	}})
	e.json("POST /api/v1/deployments/"+old+"/rollback", 202, map[string]any{"id": "new", "status": "queued"})
	e.handle("POST /api/v1/deployments/"+tokID+"/cancel", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	if _, errs, code := e.run("", "rollback"); code != 0 {
		t.Fatalf("rollback %d %s", code, errs)
	}
	if r := e.requests("POST", "/api/v1/deployments/"+old+"/rollback"); len(r) != 1 || string(r[0].Body) != "{}" {
		t.Fatalf("rollback phải gửi {} tới bản superseded: %+v", r)
	}
	if _, errs, code := e.run("", "cancel"); code != 0 || len(e.requests("POST", "/api/v1/deployments/"+tokID+"/cancel")) != 1 {
		t.Fatalf("cancel %d %s", code, errs)
	}
}
