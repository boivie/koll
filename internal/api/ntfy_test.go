package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/boivie/koll/internal/api/types"
)

func TestNtfySettings(t *testing.T) {
	f := newFixture(t)
	var gotAuth string
	var gotBody map[string]any
	status := http.StatusOK
	ntfy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		w.WriteHeader(status)
	}))
	defer ntfy.Close()
	victor := f.member("victor", "human")
	decode := func(r resp) types.NtfyTarget {
		t.Helper()
		var tg types.NtfyTarget
		if r.status != http.StatusOK || json.Unmarshal(r.body, &tg) != nil {
			t.Fatalf("%d %s", r.status, r.body)
		}
		return tg
	}

	if tg := decode(f.do("GET", "/api/v1/me/ntfy", req{token: victor})); tg.Member != "victor" || tg.URL != "" || tg.CreatedAt != nil {
		t.Fatalf("none yet: %+v", tg)
	}
	if r := f.do("POST", "/api/v1/me/ntfy/test", req{token: victor}); r.status != http.StatusNotFound {
		t.Fatalf("test without a target: %d %s", r.status, r.body)
	}
	tg := decode(f.do("PUT", "/api/v1/me/ntfy", req{token: victor, body: types.SetNtfyTarget{URL: ntfy.URL + "/koll-victor", Token: "tk_1"}}))
	if tg.URL != ntfy.URL+"/koll-victor" || !tg.HasToken || tg.CreatedAt == nil {
		t.Fatalf("set: %+v", tg)
	}
	r := f.do("GET", "/api/v1/me/ntfy", req{token: victor})
	if strings.Contains(string(r.body), "tk_1") {
		t.Fatalf("token shown: %s", r.body)
	}

	// The test push goes out now, with the token.
	r = f.do("POST", "/api/v1/me/ntfy/test", req{token: victor})
	var res types.NtfyTestResult
	_ = json.Unmarshal(r.body, &res)
	if !res.Delivered || gotAuth != "Bearer tk_1" || gotBody["topic"] != "koll-victor" || gotBody["click"] != f.srv.URL+"/needs" {
		t.Fatalf("test %s; sent %v %v", r.body, gotAuth, gotBody)
	}
	status = http.StatusUnauthorized
	r = f.do("POST", "/api/v1/me/ntfy/test", req{token: victor})
	res = types.NtfyTestResult{}
	_ = json.Unmarshal(r.body, &res)
	if res.Delivered || res.Error != "status 401" {
		t.Fatalf("failed test %s", r.body)
	}

	if r := f.do("PUT", "/api/v1/me/ntfy", req{token: victor, body: types.SetNtfyTarget{URL: "not a url"}}); r.status != http.StatusBadRequest {
		t.Fatalf("bad URL: %d %s", r.status, r.body)
	}
	if r := f.do("DELETE", "/api/v1/me/ntfy", req{token: victor}); r.status != http.StatusNoContent {
		t.Fatalf("remove: %d %s", r.status, r.body)
	}
	if tg := decode(f.do("GET", "/api/v1/me/ntfy", req{token: victor})); tg.URL != "" {
		t.Fatalf("removed: %+v", tg)
	}

	// Admins set anyone's; nobody else does; agents have none.
	tg = decode(f.do("PUT", "/api/v1/admin/members/victor/ntfy", req{token: f.adminToken, body: types.SetNtfyTarget{URL: "https://ntfy.example.com/v"}}))
	if tg.Member != "victor" || tg.HasToken {
		t.Fatalf("admin set: %+v", tg)
	}
	f.admin("GET", "/api/v1/admin/members/victor/ntfy", nil, http.StatusOK)
	agent := f.member("pm", "agent")
	if r := f.do("PUT", "/api/v1/admin/members/victor/ntfy", req{token: agent, body: types.SetNtfyTarget{URL: "https://ntfy.example.com/v"}}); r.status != http.StatusForbidden {
		t.Fatalf("agent: %d %s", r.status, r.body)
	}
	if r := f.do("PUT", "/api/v1/me/ntfy", req{token: agent, body: types.SetNtfyTarget{URL: "https://ntfy.example.com/pm"}}); r.status != http.StatusBadRequest {
		t.Fatalf("agent's own: %d %s", r.status, r.body)
	}
	f.admin("DELETE", "/api/v1/admin/members/victor/ntfy", nil, http.StatusNoContent)

	// Failed pushes are listed for admins only.
	var fs types.PushFailures
	if r := f.admin("GET", "/api/v1/admin/ntfy/failures?limit=5", nil, http.StatusOK); json.Unmarshal(r.body, &fs) != nil || fs.Failures == nil {
		t.Fatalf("failures: %s", r.body)
	}
	if r := f.do("GET", "/api/v1/admin/ntfy/failures", req{token: victor}); r.status != http.StatusForbidden {
		t.Fatalf("non-admin: %d %s", r.status, r.body)
	}
}
