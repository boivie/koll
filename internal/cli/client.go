package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/boivie/koll/internal/api/types"
)

// apiPrefix is where the server mounts its API.
const apiPrefix = "/api/v1"

// config is where the CLI finds its server.
type config struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

func (a *app) configPath() (string, error) {
	dir, err := a.env.ConfigDir()
	if err != nil {
		return "", fmt.Errorf("find the config directory: %w", err)
	}
	return filepath.Join(dir, "koll", "config"), nil
}

// loadConfig reads the server and token, either possibly empty: KOLL_URL
// and KOLL_TOKEN win over the file koll login writes, so an agent's harness
// can set them per run.
func (a *app) loadConfig() (config, error) {
	var c config
	if p, err := a.configPath(); err == nil {
		if b, err := os.ReadFile(p); err == nil {
			if err := json.Unmarshal(b, &c); err != nil {
				return config{}, fmt.Errorf("read %s: %w; run koll login <url> again", p, err)
			}
		}
	}
	if v := a.env.Getenv("KOLL_URL"); v != "" {
		c.URL = v
	}
	if v := a.env.Getenv("KOLL_TOKEN"); v != "" {
		c.Token = v
	}
	return c, nil
}

// config is loadConfig for a command that acts as a member: it needs both.
func (a *app) config() (config, error) {
	c, err := a.loadConfig()
	if err != nil {
		return config{}, err
	}
	if c.URL == "" || c.Token == "" {
		return config{}, errors.New("no server configured: set KOLL_URL and KOLL_TOKEN, or run koll login <url>")
	}
	return c, nil
}

func (a *app) writeConfig(c config) (string, error) {
	p, err := a.configPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return "", err
	}
	// The token signs in as the member: only the user may read it.
	if err := os.WriteFile(p, append(b, '\n'), 0o600); err != nil {
		return "", err
	}
	return p, os.Chmod(p, 0o600)
}

// client talks to one server as one member, in a task session or none.
type client struct {
	base    string
	token   string
	http    *http.Client
	version string
	session int64 // sent as Koll-Session when not 0
}

// client is the client for a command: in the task session the current
// directory is in, if any.
func (a *app) client() (*client, error) {
	cfg, err := a.config()
	if err != nil {
		return nil, err
	}
	c := a.clientFor(cfg)
	e, ok, err := a.currentSession(cfg.URL)
	if err != nil {
		return nil, err
	}
	if ok {
		c.session = e.ID
	}
	return c, nil
}

func (a *app) clientFor(c config) *client {
	return &client{base: strings.TrimRight(c.URL, "/"), token: c.Token, http: a.env.HTTP, version: a.env.Version}
}

// do sends a request and decodes the response into out, answering the raw
// body too, for --json. Any status but 2xx is an *APIError.
func (c *client) do(ctx context.Context, method, path string, query url.Values, in, out any) ([]byte, error) {
	if in == nil {
		return c.send(ctx, method, path, query, "", nil, out)
	}
	b, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	return c.send(ctx, method, path, query, "application/json", b, out)
}

// send is do with a body already encoded, of type ctype: a plan document
// goes to the server as it was written.
func (c *client) send(ctx context.Context, method, path string, query url.Values, ctype string, in []byte, out any) ([]byte, error) {
	var body io.Reader
	if in != nil {
		body = bytes.NewReader(in)
	}
	return c.stream(ctx, method, path, query, ctype, body, out)
}

// stream is send with a body read as it goes out, so an upload is never
// held in memory.
func (c *client) stream(ctx context.Context, method, path string, query url.Values, ctype string, body io.Reader, out any) ([]byte, error) {
	resp, err := c.request(ctx, method, path, query, ctype, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close() //nolint:errcheck
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read the response from %s: %w", c.base, err)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return nil, fmt.Errorf("the server at %s sent a response this koll cannot read: %w", c.base, err)
		}
	}
	return raw, nil
}

// download copies a response body to w as it arrives, such as a file.
func (c *client) download(ctx context.Context, path string, w io.Writer) error {
	resp, err := c.request(ctx, http.MethodGet, path, nil, "", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck
	if _, err := io.Copy(w, resp.Body); err != nil {
		return fmt.Errorf("download from %s: %w", c.base, err)
	}
	return nil
}

// request sends a request and answers a 2xx response for the caller to
// read and close. Any other status is an *APIError.
func (c *client) request(ctx context.Context, method, path string, query url.Values, ctype string, body io.Reader) (*http.Response, error) {
	u := c.base + apiPrefix + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, fmt.Errorf("bad server URL %q: %w", c.base, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", ctype)
	}
	req.Header.Set("Accept", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set(types.ClientVersionHeader, c.version)
	if c.session != 0 {
		req.Header.Set(types.SessionHeader, strconv.FormatInt(c.session, 10))
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot reach the Koll server at %s: %w", c.base, err)
	}
	if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
		return resp, nil
	}
	defer resp.Body.Close() //nolint:errcheck
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read the response from %s: %w", c.base, err)
	}
	ae := &APIError{Status: resp.StatusCode}
	if err := json.Unmarshal(raw, &ae.Body); err != nil || ae.Body.Code == "" {
		ae.Body = types.Error{Code: "internal", Message: fmt.Sprintf("the server at %s answered %s", c.base, resp.Status)}
	}
	return nil, ae
}

// esc escapes one path segment.
func esc(s string) string { return url.PathEscape(s) }

// watch follows the server's live stream of the changes that concern the
// member, and signals changed on every event it sends, the first one
// included, so a change made before the stream was open is not missed. A
// dropped stream is opened again until ctx ends. A server older than the
// mine filter sends every change on the member's boards, which only wakes
// the reader more often. A stream that ends or cannot be opened signals
// changed too: the server ends one sent in a task session when the session
// ends, and the reader's next request then says so (session_ended).
func (c *client) watch(ctx context.Context, changed chan<- struct{}) {
	// The stream never ends by itself, so it must not be cut by the client's
	// timeout for ordinary requests; ctx bounds it instead.
	hc := *c.http
	hc.Timeout = 0
	sc := &client{base: c.base, token: c.token, http: &hc, version: c.version, session: c.session}
	for ctx.Err() == nil {
		resp, err := sc.request(ctx, http.MethodGet, "/live", url.Values{"mine": {"true"}}, "", nil)
		if err == nil {
			lines := bufio.NewScanner(resp.Body)
			for lines.Scan() {
				if strings.HasPrefix(lines.Text(), "event:") {
					select {
					case changed <- struct{}{}:
					default:
					}
				}
			}
			resp.Body.Close() //nolint:errcheck
		}
		select {
		case changed <- struct{}{}:
		default:
		}
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
	}
}
