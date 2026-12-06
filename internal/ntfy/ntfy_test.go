package ntfy

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSplit(t *testing.T) {
	for _, tc := range []struct{ in, root, topic string }{
		{"https://ntfy.sh/my-topic", "https://ntfy.sh/", "my-topic"},
		{"https://ntfy.sh/my-topic/", "https://ntfy.sh/", "my-topic"},
		{"http://home.lan:8080/ntfy/Koll_1", "http://home.lan:8080/ntfy/", "Koll_1"},
	} {
		root, topic, err := Split(tc.in)
		if err != nil || root != tc.root || topic != tc.topic {
			t.Errorf("Split(%q) = %q, %q, %v", tc.in, root, topic, err)
		}
	}
	for _, bad := range []string{"", "ntfy.sh/x", "ftp://ntfy.sh/x", "https://ntfy.sh", "https://ntfy.sh/", "https://ntfy.sh/a b", "https://ntfy.sh/x?y=1"} {
		if _, _, err := Split(bad); err == nil {
			t.Errorf("Split(%q) accepted", bad)
		}
	}
}

func TestSend(t *testing.T) {
	var got struct {
		path, auth string
		body       map[string]any
	}
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.path, got.auth = r.URL.Path, r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got.body)
		w.WriteHeader(status)
		_, _ = w.Write([]byte("nope"))
	}))
	defer srv.Close()
	m := Message{Title: "Måla huset", Message: "pm asked you a question", Click: "https://koll.example.com/house/paint"}
	if err := Send(context.Background(), NewClient(), srv.URL+"/topic", "tk_1", m); err != nil {
		t.Fatal(err)
	}
	if got.path != "/" || got.auth != "Bearer tk_1" || got.body["topic"] != "topic" || got.body["title"] != "Måla huset" ||
		got.body["message"] != m.Message || got.body["click"] != m.Click {
		t.Fatalf("got %+v", got)
	}
	status = http.StatusForbidden
	if err := Send(context.Background(), NewClient(), srv.URL+"/topic", "", m); err == nil || err.Error() != "status 403: nope" {
		t.Fatalf("err %v", err)
	}
	if got.auth != "" {
		t.Fatalf("auth %q without a token", got.auth)
	}
}
