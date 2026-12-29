package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// rateLimitDelay is how long to wait before asking again after a service
// answered 429: n8n allows 5 logins per owner per minute, so a few runs of
// `devstack up` in a row make it refuse until the minute is over.
var rateLimitDelay = 5 * time.Second

// jsonRequest sends a JSON request to a service dialled at base with host as the
// Host header (see proxyEndpoint), with bearer as the bearer token when it is not
// empty, and returns the body of a 2xx answer; anything else is an error carrying
// the message that message finds in the body. The proxy answers 404 or 5xx until
// it has picked up the service's route, so those are retried briefly, and a 429 is
// waited out.
func jsonRequest(ctx context.Context, hc *http.Client, base, host, bearer, method, path string, body any, message func([]byte) string) ([]byte, int, error) {
	var payload []byte
	if body != nil {
		payload, _ = json.Marshal(body)
	}
	var out []byte
	var status int
	var err error
	for attempt := 0; ; attempt++ {
		out, status, err = jsonRequestOnce(ctx, hc, base, host, bearer, method, path, payload, message)
		limited := status == http.StatusTooManyRequests
		if err == nil || attempt == 15 || (!limited && status != http.StatusNotFound && status < 500 && status != 0) {
			return out, status, err
		}
		delay := retryDelay
		if limited {
			delay = rateLimitDelay
		}
		select {
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		case <-time.After(delay):
		}
	}
}

func jsonRequestOnce(ctx context.Context, hc *http.Client, base, host, bearer, method, path string, payload []byte, message func([]byte) string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(payload))
	if err != nil {
		return nil, 0, err
	}
	req.Host = host
	if len(payload) > 0 { // Activepieces refuses an empty body that claims to be JSON
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return b, resp.StatusCode, fmt.Errorf("%s %s answered %s: %s", method, path, resp.Status, message(b))
	}
	return b, resp.StatusCode, nil
}
