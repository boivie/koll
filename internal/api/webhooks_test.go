package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/webhook"
)

func TestWebhookAdmin(t *testing.T) {
	f := newFixture(t)
	var gotSig, gotTS string
	var gotBody []byte
	status := http.StatusOK
	rc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSig, gotTS = r.Header.Get(webhook.HeaderSignature), r.Header.Get(webhook.HeaderTimestamp)
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(status)
	}))
	defer rc.Close()
	f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "House"}, http.StatusCreated)

	r := f.admin("POST", "/api/v1/admin/webhooks", types.CreateWebhook{URL: rc.URL, Boards: []string{"house"},
		EventTypes: []string{"step.asked"}}, http.StatusCreated)
	var created types.CreatedWebhook
	if err := json.Unmarshal(r.body, &created); err != nil {
		t.Fatal(err)
	}
	if created.Secret == "" || created.URL != rc.URL || len(created.Boards) != 1 || created.Boards[0] != "house" ||
		len(created.EventTypes) != 1 {
		t.Fatalf("created %s", r.body)
	}
	r = f.admin("GET", "/api/v1/admin/webhooks", nil, http.StatusOK)
	if strings.Contains(string(r.body), created.Secret) || !strings.Contains(string(r.body), rc.URL) {
		t.Fatalf("list %s", r.body)
	}
	if r := f.do("POST", "/api/v1/admin/webhooks", req{token: f.adminToken, body: types.CreateWebhook{URL: rc.URL, EventTypes: []string{"nope"}}}); r.status != http.StatusBadRequest {
		t.Fatalf("bad type: %d %s", r.status, r.body)
	}

	// The test event is sent now, signed with the secret.
	path := "/api/v1/admin/webhooks/" + itoa(created.ID)
	r = f.admin("POST", path+"/test", nil, http.StatusOK)
	var res types.WebhookTestResult
	_ = json.Unmarshal(r.body, &res)
	if !res.Delivered || !webhook.Verify(created.Secret, gotTS, gotSig, gotBody) || !strings.Contains(string(gotBody), `"type":"webhook.test"`) {
		t.Fatalf("test %s; sent %s", r.body, gotBody)
	}
	status = http.StatusInternalServerError
	r = f.admin("POST", path+"/test", nil, http.StatusOK)
	res = types.WebhookTestResult{}
	_ = json.Unmarshal(r.body, &res)
	if res.Delivered || res.Error != "status 500" {
		t.Fatalf("failed test %s", r.body)
	}

	every := []string{}
	disabled := true
	r = f.admin("PATCH", path, types.UpdateWebhook{Boards: &every, Disabled: &disabled}, http.StatusOK)
	var upd types.Webhook
	_ = json.Unmarshal(r.body, &upd)
	if upd.DisabledAt == nil || len(upd.Boards) != 0 {
		t.Fatalf("updated %s", r.body)
	}
	r = f.admin("GET", "/api/v1/admin/webhooks/failures?limit=5", nil, http.StatusOK)
	if strings.TrimSpace(string(r.body)) != `{"failures":[]}` {
		t.Fatalf("failures %s", r.body)
	}
	f.admin("PATCH", "/api/v1/admin/webhooks/999", types.UpdateWebhook{Disabled: &disabled}, http.StatusNotFound)

	// Agents and other humans are refused.
	agent := f.member("pm", "agent")
	if r := f.do("GET", "/api/v1/admin/webhooks", req{token: agent}); r.status != http.StatusForbidden || r.errCode() != "forbidden_for_agents" {
		t.Fatalf("agent: %d %s", r.status, r.body)
	}
}
