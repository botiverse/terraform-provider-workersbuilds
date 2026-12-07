// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

type client struct {
	base     string
	token    string
	http     *http.Client
	createMu sync.Mutex
}

func newClient(token string) *client {
	return &client{base: "https://api.cloudflare.com/client/v4/accounts/", token: token,
		http: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Never echo the request, raw response, or token in Terraform diagnostics.
func (c *client) request(ctx context.Context, method, path string, body, result any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("Cloudflare %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Cloudflare %s %s: HTTP %d (ray %s)", method, path, resp.StatusCode, resp.Header.Get("cf-ray"))
	}
	if result == nil && resp.StatusCode == http.StatusNoContent {
		return nil
	}
	var envelope struct {
		Success bool
		Result  json.RawMessage
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&envelope); err != nil {
		return fmt.Errorf("decode Cloudflare response: %w", err)
	}
	if !envelope.Success {
		return fmt.Errorf("Cloudflare %s %s did not succeed", method, path)
	}
	if result == nil {
		return nil
	}
	if len(envelope.Result) == 0 || string(envelope.Result) == "null" {
		return fmt.Errorf("Cloudflare %s %s returned no result", method, path)
	}
	return json.Unmarshal(envelope.Result, result)
}
