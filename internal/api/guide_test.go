package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/boivie/koll/internal/api/types"
)

func TestGuideIsServedWithoutSigningIn(t *testing.T) {
	srv := newTestServer(t)
	resp, body := get(t, srv.URL+GuidePath)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/markdown") {
		t.Errorf("Content-Type %q", ct)
	}
	for _, want := range []string{"# Koll", "## The work loop", "## Commands", "## Topics", "plan-document", "koll help gardening"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("the guide lacks %q", want)
		}
	}
	for _, unwanted := range []string{"\n# Plan documents\n", "\n# Commands\n"} {
		if strings.Contains(string(body), unwanted) {
			t.Errorf("the entrypoint guide should not inline %q", unwanted)
		}
	}

	resp, body = get(t, srv.URL+GuidePath+"/all")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	for _, want := range []string{"# Koll", "## The work loop", "# Attention", "# Plan documents", "# Commands", srv.URL + "/api/v1/schema/plan.json"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("the full guide lacks %q", want)
		}
	}

	resp, body = get(t, srv.URL+GuidePath+"/install")
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(string(body), "# Installing the CLI") {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}

	resp, body = get(t, srv.URL+GuidePath+"/nope")
	var e types.Error
	if err := json.Unmarshal(body, &e); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound || e.Code != "not_found" || !strings.Contains(e.Message, "concepts, gardening") {
		t.Fatalf("status %d: %+v", resp.StatusCode, e)
	}
}

// An old CLI must not read a guide describing commands it lacks.
func TestGuideRefusesAnOldClient(t *testing.T) {
	srv := newTestServer(t)
	req, _ := http.NewRequest(http.MethodGet, srv.URL+GuidePath, nil)
	req.Header.Set(types.ClientVersionHeader, "0.0.1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d", resp.StatusCode)
	}
}
