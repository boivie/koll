// Package ntfy sends push notifications to an ntfy topic. It knows nothing
// of what a push says: the domain writes the title and message, and this
// package publishes them.
package ntfy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Timeout bounds one request, so a hanging server holds up only its own
// pushes.
const Timeout = 10 * time.Second

// Message is one push.
type Message struct {
	Title   string
	Message string
	Click   string // opened when the notification is tapped
	Tags    []string
}

// topicPattern is the topic names ntfy accepts.
var topicPattern = regexp.MustCompile(`^[-_A-Za-z0-9]{1,64}$`)

// Split parses a topic URL (https://ntfy.sh/my-topic, or a self-hosted
// server's, perhaps under a path) into the server's root URL and the topic.
func Split(topicURL string) (root, topic string, err error) {
	u, err := url.Parse(strings.TrimSpace(topicURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return "", "", errors.New("want an absolute http or https URL such as https://ntfy.sh/my-topic")
	}
	p := strings.TrimSuffix(u.Path, "/")
	i := strings.LastIndex(p, "/")
	topic = p[i+1:]
	if !topicPattern.MatchString(topic) {
		return "", "", errors.New("the URL must end in a topic name: 1-64 letters, digits, - and _")
	}
	u.Path = p[:i+1]
	u.RawPath = ""
	return u.String(), topic, nil
}

// NewClient is the client pushes go through. It follows no redirects: a
// POST redirected would arrive as a GET, so a redirect counts as a failure.
func NewClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Send publishes m to the topic at topicURL and answers nil when the server
// took it (any 2xx status). It publishes as JSON to the server's root, so
// titles in any language arrive intact, which headers would not carry.
// token, when set, is sent as a bearer token, for protected topics. The
// request ends after Timeout or when ctx ends, whichever is first.
func Send(ctx context.Context, client *http.Client, topicURL, token string, m Message) error {
	root, topic, err := Split(topicURL)
	if err != nil {
		return fmt.Errorf("ntfy URL %q: %w", topicURL, err)
	}
	body, err := json.Marshal(struct {
		Topic   string   `json:"topic"`
		Title   string   `json:"title,omitempty"`
		Message string   `json:"message"`
		Click   string   `json:"click,omitempty"`
		Tags    []string `json:"tags,omitempty"`
	}{topic, m.Title, m.Message, m.Click, m.Tags})
	if err != nil {
		return fmt.Errorf("encode push: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, root, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Koll-Ntfy")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck
	// A little of the body says why the server refused; the rest is read
	// and dropped so the connection can be reused.
	snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg := fmt.Sprintf("status %d", resp.StatusCode)
		if s := strings.TrimSpace(string(snippet)); s != "" {
			msg += ": " + s
		}
		return errors.New(msg)
	}
	return nil
}
