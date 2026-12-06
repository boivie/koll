package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"go.uber.org/zap"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/store"
	"github.com/boivie/koll/internal/version"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return newFixture(t).srv
}

func get(t *testing.T, url string) (*http.Response, []byte) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, body
}

func TestGetVersion(t *testing.T) {
	srv := newTestServer(t)
	resp, body := get(t, srv.URL+"/api/v1/version")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	var v types.Version
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatal(err)
	}
	want := types.Version{ServerVersion: version.Version, MinClientVersion: version.MinClientVersion, SchemaVersion: store.SchemaVersion()}
	if v != want {
		t.Fatalf("got %+v, want %+v", v, want)
	}
}

func TestOpenAPIDocument(t *testing.T) {
	srv := newTestServer(t)
	resp, body := get(t, srv.URL+"/api/v1/openapi.json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var doc struct {
		Paths map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	if _, ok := doc.Paths["/api/v1/version"]; !ok {
		t.Fatalf("no /api/v1/version in %v", doc.Paths)
	}
}

func TestEveryDomainCodeHasAStatus(t *testing.T) {
	for _, c := range domain.Codes() {
		if _, ok := statusOf[c]; !ok {
			t.Errorf("%s has no HTTP status", c)
		}
	}
}

// The body of every error decodes as types.Error, which is what the CLI reads.
func TestErrorBodyIsTypesError(t *testing.T) {
	s := &server{log: zap.NewNop()}
	err := s.fail(&domain.Error{Code: domain.CodeMissingFields, Message: "fill the fields",
		Details: domain.Details{MissingFields: []string{"quotes"}}})
	var se huma.StatusError
	if !errors.As(err, &se) || se.GetStatus() != http.StatusUnprocessableEntity {
		t.Fatalf("got %v", err)
	}
	b, _ := json.Marshal(err)
	var got types.Error
	if e := json.Unmarshal(b, &got); e != nil {
		t.Fatal(e)
	}
	if got.Code != "missing_fields" || got.Message != "fill the fields" || got.Details == nil || got.Details.MissingFields[0] != "quotes" {
		t.Fatalf("decoded %+v from %s", got, b)
	}

	err = s.fail(errors.New("disk on fire"))
	if !errors.As(err, &se) || se.GetStatus() != http.StatusInternalServerError || strings.Contains(err.Error(), "fire") {
		t.Fatalf("an internal error leaked or kept the wrong status: %v", err)
	}
}

func TestHumaErrorsUseTheSameShape(t *testing.T) {
	err := huma.NewError(http.StatusUnprocessableEntity, "validation failed",
		&huma.ErrorDetail{Location: "body.title", Message: "expected string"})
	b, _ := json.Marshal(err)
	var got types.Error
	if e := json.Unmarshal(b, &got); e != nil {
		t.Fatal(e)
	}
	if got.Code != "invalid" || got.Details == nil || got.Details.Errors[0].Location != "body.title" {
		t.Fatalf("decoded %+v from %s", got, b)
	}
}
