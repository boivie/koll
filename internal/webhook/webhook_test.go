package webhook

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSignAndVerify(t *testing.T) {
	body := []byte(`{"delivery_id":1}`)
	sig := Sign("s3cret", 1700000000, body)
	if !strings.HasPrefix(sig, "sha256=") || len(sig) != len("sha256=")+64 {
		t.Fatalf("signature %q", sig)
	}
	if !Verify("s3cret", "1700000000", sig, body) {
		t.Fatal("a good signature did not verify")
	}
	for _, c := range []struct{ secret, ts, sig, body string }{
		{"other", "1700000000", sig, string(body)},
		{"s3cret", "1700000001", sig, string(body)},
		{"s3cret", "1700000000", sig, `{"delivery_id":2}`},
		{"s3cret", "x", sig, string(body)},
	} {
		if Verify(c.secret, c.ts, c.sig, []byte(c.body)) {
			t.Errorf("verified %+v", c)
		}
	}
}

func TestSend(t *testing.T) {
	var got *http.Request
	var gotBody []byte
	status := http.StatusNoContent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(status)
		_, _ = w.Write([]byte("  busy, come back later \n"))
	}))
	defer srv.Close()
	now := time.Unix(1700000000, 0)
	body := []byte(`{"events":[]}`)
	if err := Send(context.Background(), NewClient(), srv.URL, "s3cret", 7, body, now); err != nil {
		t.Fatal(err)
	}
	if got.Method != http.MethodPost || got.Header.Get(HeaderDelivery) != "7" || got.Header.Get(HeaderTimestamp) != "1700000000" ||
		got.Header.Get("Content-Type") != "application/json" || string(gotBody) != string(body) ||
		!Verify("s3cret", got.Header.Get(HeaderTimestamp), got.Header.Get(HeaderSignature), gotBody) {
		t.Fatalf("request %v %s", got.Header, gotBody)
	}

	status = http.StatusServiceUnavailable
	err := Send(context.Background(), NewClient(), srv.URL, "s3cret", 7, body, now)
	if err == nil || err.Error() != "status 503: busy, come back later" {
		t.Fatalf("got %v", err)
	}
	// A redirect is not followed: it would turn the POST into a GET.
	status = http.StatusFound
	if err := Send(context.Background(), NewClient(), srv.URL, "s3cret", 7, body, now); err == nil || !strings.HasPrefix(err.Error(), "status 302") {
		t.Fatalf("got %v", err)
	}
}
