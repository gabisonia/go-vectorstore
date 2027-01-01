// Package nativehttp runs JSON requests for native REST collection adapters.
package nativehttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client never follows redirects or replays requests at the application layer.
type Client struct {
	endpoint     string
	httpClient   *http.Client
	statusError  func(int) error
	unknownWrite error
}

// New accepts a service origin and a fixed API prefix.
func New(endpoint, prefix string, t http.RoundTripper, statusError func(int) error, unknown error) (*Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Trim(u.Path, "/") != "" {
		return nil, errors.New("invalid native service origin")
	}
	return &Client{u.Scheme + "://" + u.Host + prefix, &http.Client{Transport: t, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, statusError, unknown}, nil
}

// Request expects exactly one JSON value on success when out is non-nil.
func (c *Client) Request(ctx context.Context, method, path string, body, out any, write bool) error {
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			err = c.statusError(resp.StatusCode)
			if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != 408 {
				return err
			}
		} else if out != nil {
			err = decodeResponse(resp.Body, out, 32<<20)
		}
	}
	if write && err != nil {
		return errors.Join(c.unknownWrite, err)
	}
	return err
}

func decodeResponse(body io.Reader, out any, limit int64) error {
	// One extra byte distinguishes a real EOF from the size limit.
	r := &io.LimitedReader{R: body, N: limit + 1}
	decoder := json.NewDecoder(r)
	decoder.UseNumber()
	if err := decoder.Decode(out); err != nil {
		return err
	}
	// Check through the same decoder so buffered trailing data is visible.
	_, err := decoder.Token()
	switch {
	case err == nil:
		return errors.New("unexpected data after JSON response")
	case err != io.EOF:
		return err
	case r.N == 0:
		return errors.New("JSON response exceeds size limit")
	default:
		return nil
	}
}
