// Package api gọi API công khai /api/v1 của LenVPS (docs/API.md).
package api

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/lenvps/cli/internal/apiurl"
	"github.com/lenvps/cli/internal/buildinfo"
)

const (
	// requestTimeout: một request API bình thường không nên lâu hơn thế.
	requestTimeout = 60 * time.Second
	maxResponse    = 16 << 20
	maxErrorBody   = 64 << 10
	maxRedirects   = 5
	// maxRetryWait: Retry-After dài hơn thì báo lỗi thay vì treo terminal.
	maxRetryWait = 60 * time.Second
	maxRetries   = 3
)

// Client gửi request kèm token. Token không bao giờ được in hay ghi log.
type Client struct {
	base  *url.URL
	token string
	hc    *http.Client
	// TokenFromEnv: token lấy từ LENVPS_TOKEN, để gợi ý sửa đúng chỗ khi bị 401.
	TokenFromEnv bool
	// Sleep chờ giữa các lần thử lại; test thay bằng hàm không chờ.
	Sleep func(ctx context.Context, d time.Duration) error
	// Notify in thông báo cho người dùng (ra stderr), ví dụ khi đang chờ Retry-After.
	Notify func(msg string)
}

// New tạo client cho base (đã qua apiurl.Parse). token rỗng nghĩa là gọi không đăng nhập.
func New(base *url.URL, token string) *Client {
	return &Client{base: base, token: token, hc: newHTTPClient(base), Sleep: sleepCtx, Notify: func(string) {}}
}

// Base trả địa chỉ API đang dùng.
func (c *Client) Base() *url.URL { return c.base }

// HasToken cho biết client có token không.
func (c *Client) HasToken() bool { return c.token != "" }

func newHTTPClient(base *url.URL) *http.Client {
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 45 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		ForceAttemptHTTP2:     true,
		TLSClientConfig:       TLSConfig(),
	}
	return &http.Client{
		Transport: tr,
		Timeout:   requestTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// Không theo chuyển hướng sang host hay scheme khác: token (Authorization) và body
			// không được đi tới chỗ người dùng không chọn.
			if len(via) >= maxRedirects {
				return errors.New("máy chủ chuyển hướng quá nhiều lần")
			}
			if !apiurl.SameOrigin(req.URL, base) {
				return &RedirectError{From: apiurl.Origin(base), To: req.URL.Scheme + "://" + req.URL.Host}
			}
			return nil
		},
	}
}

// TLSConfig: TLS 1.2 trở lên, với TLS 1.2 chỉ bộ mã ECDHE + AES-GCM (AEAD, không ChaCha20).
func TLSConfig() *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		CipherSuites: []uint16{
			tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
		},
	}
}

// Path ghép đường dẫn /api/v1/… và escape từng đoạn, để ID hay tên biến không đổi được đường dẫn.
func Path(segs ...string) string {
	var b strings.Builder
	b.WriteString("/api/v1")
	for _, s := range segs {
		b.WriteByte('/')
		switch s {
		case ".", "..", "":
			b.WriteString(strings.Repeat("%2E", max(len(s), 1)))
		default:
			b.WriteString(url.PathEscape(s))
		}
	}
	return b.String()
}

// Get, Post, Put, Patch, Delete là cách gọi tắt của Do.
func (c *Client) Get(ctx context.Context, path string, q url.Values, out any) error {
	return c.Do(ctx, http.MethodGet, path, q, nil, out)
}

func (c *Client) Post(ctx context.Context, path string, body, out any) error {
	return c.Do(ctx, http.MethodPost, path, nil, body, out)
}

func (c *Client) Put(ctx context.Context, path string, body, out any) error {
	return c.Do(ctx, http.MethodPut, path, nil, body, out)
}

func (c *Client) Patch(ctx context.Context, path string, body, out any) error {
	return c.Do(ctx, http.MethodPatch, path, nil, body, out)
}

func (c *Client) Delete(ctx context.Context, path string, q url.Values) error {
	return c.Do(ctx, http.MethodDelete, path, q, nil, nil)
}

// GetOnce gửi một GET, không tự chờ khi bị 429: người gọi tự quyết (đọc log theo dõi thì chờ,
// đọc một lần thì báo lỗi).
func (c *Client) GetOnce(ctx context.Context, path string, q url.Values, out any) error {
	resp, err := c.send(ctx, http.MethodGet, path, q, nil)
	if err != nil {
		return err
	}
	return c.finish(resp, out)
}

// Do gửi một request JSON, tự chờ và thử lại khi bị 429, giải mã phản hồi vào out.
func (c *Client) Do(ctx context.Context, method, path string, q url.Values, body, out any) error {
	payload, err := encodeBody(method, body)
	if err != nil {
		return err
	}
	for attempt := 0; ; attempt++ {
		resp, err := c.send(ctx, method, path, q, payload)
		if err != nil {
			return err
		}
		if resp.StatusCode == http.StatusTooManyRequests && attempt < maxRetries {
			wait := retryAfter(resp.Header.Get("Retry-After"), time.Now())
			if wait <= maxRetryWait {
				drain(resp)
				c.Notify(fmt.Sprintf("Máy chủ báo gọi quá nhanh, chờ %d giây rồi thử lại…", int(wait.Round(time.Second)/time.Second)))
				if err := c.Sleep(ctx, wait); err != nil {
					return err
				}
				continue
			}
		}
		return c.finish(resp, out)
	}
}

func encodeBody(method string, body any) ([]byte, error) {
	if body == nil {
		if method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch {
			return []byte("{}"), nil
		}
		return nil, nil
	}
	return json.Marshal(body)
}

func (c *Client) send(ctx context.Context, method, path string, q url.Values, payload []byte) (*http.Response, error) {
	u := apiurl.Origin(c.base) + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var rd io.Reader
	if payload != nil {
		rd = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", buildinfo.UserAgent())
	if method != http.MethodGet && method != http.MethodHead {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var re *RedirectError
		if errors.As(err, &re) {
			return nil, re
		}
		return nil, &NetError{Origin: apiurl.Origin(c.base), Err: err}
	}
	return resp, nil
}

func (c *Client) finish(resp *http.Response, out any) error {
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return c.readError(resp)
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		drain(resp)
		return nil
	}
	dec := json.NewDecoder(io.LimitReader(resp.Body, maxResponse))
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("phản hồi của máy chủ không đọc được (HTTP %d): %w", resp.StatusCode, err)
	}
	return nil
}

func drain(resp *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorBody))
	resp.Body.Close()
}

// NetError: request không nhận được câu trả lời (DNS, TCP, TLS, hết giờ).
type NetError struct {
	Origin string
	Err    error
}

func (e *NetError) Error() string {
	return fmt.Sprintf("không kết nối được %s: %v", e.Origin, e.Err)
}

func (e *NetError) Unwrap() error { return e.Err }

// RedirectError: máy chủ chuyển hướng sang origin khác, CLI không theo.
type RedirectError struct{ From, To string }

func (e *RedirectError) Error() string {
	return fmt.Sprintf("máy chủ chuyển hướng từ %s sang %s: CLI không theo chuyển hướng sang host khác", e.From, e.To)
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
