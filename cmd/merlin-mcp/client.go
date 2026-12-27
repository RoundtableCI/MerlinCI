package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// maxResponse bounds what one API response may bring into a model's context.
const maxResponse = 256 << 10

// client talks to merlin-api.
type client struct {
	url   string
	token string
	http  *http.Client
}

// newClient refuses to send the API token unencrypted to another machine.
func newClient(apiURL, token string) (*client, error) {
	if token == "" {
		return nil, errors.New("MERLIN_API_TOKEN is not set")
	}
	u, err := url.Parse(apiURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("MERLIN_API_URL is not a URL: %q", apiURL)
	}
	ip := net.ParseIP(u.Hostname())
	local := u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return nil, errors.New("MERLIN_API_URL must use https, except for localhost")
	}
	return &client{url: strings.TrimRight(apiURL, "/"), token: token, http: &http.Client{Timeout: 60 * time.Second}}, nil
}

// do sends a request and returns the response body, or an error carrying the
// API's own message. A response over maxResponse is cut and says so.
func (c *client) do(ctx context.Context, method, path string, body any) ([]byte, error) {
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.url+path, payload)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if method != http.MethodGet {
			// The request may have arrived even though no answer did.
			return nil, fmt.Errorf("no answer from merlin-api at %s. The action may still have happened: check before repeating it", c.url)
		}
		return nil, fmt.Errorf("cannot reach merlin-api at %s: is it running?", c.url)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Error != "" {
			return nil, fmt.Errorf("merlin-api: %s", e.Error)
		}
		return nil, fmt.Errorf("merlin-api returned status %d", resp.StatusCode)
	}
	if len(raw) > maxResponse {
		raw = append(raw[:maxResponse], "\n[cut: the response is longer than this]"...)
	}
	return raw, nil
}

func (c *client) get(ctx context.Context, path string) ([]byte, error) {
	return c.do(ctx, http.MethodGet, path, nil)
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,199}$`)

// checkID keeps an ID from changing which API route is called.
func checkID(id string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("%q is not a MerlinCI ID", id)
	}
	return nil
}
