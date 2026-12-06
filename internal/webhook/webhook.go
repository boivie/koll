// Package webhook sends signed webhook deliveries. It knows nothing of what
// a delivery says: the domain builds the body, and this package signs it and
// posts it.
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Headers a delivery carries.
const (
	HeaderSignature = "X-Koll-Signature"
	HeaderTimestamp = "X-Koll-Timestamp"
	HeaderDelivery  = "X-Koll-Delivery"
)

// Timeout bounds one request, so a hanging receiver holds up only its own
// deliveries.
const Timeout = 10 * time.Second

// Sign is the signature of a body sent at timestamp (Unix seconds):
// "sha256=" and the hex HMAC-SHA256, keyed with the subscription's secret,
// of the timestamp, a ".", and the body. Covering the timestamp lets a
// receiver refuse an old delivery replayed by someone who captured it.
func Sign(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	mac.Write([]byte("."))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// Verify checks a delivery's signature, as a receiver would: timestamp and
// signature are the headers' values.
func Verify(secret, timestamp, signature string, body []byte) bool {
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return false
	}
	return hmac.Equal([]byte(Sign(secret, ts, body)), []byte(signature))
}

// NewClient is the client deliveries go through. It follows no redirects:
// a POST redirected would arrive as a GET, so a redirect counts as a
// failure that tells the admin to fix the URL.
func NewClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Send posts a delivery and answers nil when the receiver took it (any 2xx
// status). The request ends after Timeout or when ctx ends, whichever is
// first. now is when it is sent, which the signature covers.
func Send(ctx context.Context, client *http.Client, url, secret string, deliveryID int64, body []byte, now time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	ts := now.Unix()
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Koll-Webhook")
	req.Header.Set(HeaderDelivery, strconv.FormatInt(deliveryID, 10))
	req.Header.Set(HeaderTimestamp, strconv.FormatInt(ts, 10))
	req.Header.Set(HeaderSignature, Sign(secret, ts, body))
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck
	// A little of the body says why a receiver refused; the rest is read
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
