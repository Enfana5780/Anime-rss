package httpclient

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Enfana5780/anime-rss/internal/util"
)

const DefaultUserAgent = "AnimeRSS/0.5.1 (+https://github.com/Enfana5780/anime-rss)"

type Client struct {
	mu             sync.Mutex
	lastRequest    map[string]time.Time
	backoff        map[string]*backoffState
	direct         http.RoundTripper
	proxied        *http.Transport
	proxyURL       string
	interval       time.Duration
	maxBody        int64
	defaultTimeout time.Duration
	log            *util.Logger
}

type backoffState struct {
	failures    int
	nextAllowed time.Time
}

type Response struct {
	Body   []byte
	Status int
	Header http.Header
	Hash   string
	URL    string
}

type RequestOptions struct {
	SourceID string
	// Notification delivery has its own retry policy, independent of feeds.
	IndependentRetry bool
	ProxyMode        string // direct or proxy
	Timeout          time.Duration
	Headers          map[string]string
	Method           string
	Body             []byte
}

func New(log *util.Logger) *Client {
	return NewWithTransport(log, &http.Transport{MaxIdleConns: 32, IdleConnTimeout: 90 * time.Second, Proxy: metadataProxy})
}

// Respect HTTPS_PROXY/NO_PROXY for public episode lookups only. Never forward
// downloader, webhook or other private traffic to a system environment proxy.
func metadataProxy(req *http.Request) (*url.URL, error) {
	if req.Method != http.MethodGet || req.URL.Scheme != "https" {
		return nil, nil
	}
	path := req.URL.Path
	switch req.URL.Host {
	case "api.bgm.tv":
		if strings.HasPrefix(path, "/v0/subjects/") {
			return http.ProxyFromEnvironment(req)
		}
	case "bangumi.tv", "bgm.tv":
		if strings.HasPrefix(path, "/subject/") {
			return http.ProxyFromEnvironment(req)
		}
	case "mikanani.kas.pub", "mikanani.me":
		if strings.HasPrefix(path, "/images/Bangumi/") || strings.HasPrefix(path, "/Home/Bangumi/") || path == "/api/v1/bangumi" || strings.HasPrefix(path, "/api/v1/bangumi/") || path == "/api/v1/search" {
			return http.ProxyFromEnvironment(req)
		}
	}
	return nil, nil
}

// NewWithTransport allows offline integration tests to supply a direct transport.
func NewWithTransport(log *util.Logger, transport http.RoundTripper) *Client {
	c := &Client{
		lastRequest:    map[string]time.Time{},
		backoff:        map[string]*backoffState{},
		interval:       2 * time.Second,
		maxBody:        16 * 1024 * 1024,
		defaultTimeout: 15 * time.Second,
		log:            log,
	}
	c.direct = transport
	c.proxied = newProxyTransport(nil)
	return c
}

func newProxyTransport(u *url.URL) *http.Transport {
	t := &http.Transport{
		MaxIdleConns:      16,
		IdleConnTimeout:   90 * time.Second,
		ForceAttemptHTTP2: false,
		TLSClientConfig:   &tls.Config{NextProtos: []string{"http/1.1"}},
	}
	if u != nil {
		t.Proxy = http.ProxyURL(u)
	}
	return t
}

func (c *Client) SetInterval(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.interval = d
}

func (c *Client) SetMaxBody(n int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.maxBody = n
}

func (c *Client) SetProxyURL(raw string) error {
	raw = strings.TrimSpace(raw)
	var u *url.URL
	if raw != "" {
		var err error
		u, err = url.Parse(raw)
		if err != nil {
			return err
		}
		if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
			return fmt.Errorf("代理地址必须是有效的 http/https 地址")
		}
	}
	// Never clone a Transport that has already been used: its internal
	// HTTP/1.1-vs-HTTP/2 state may have been initialised before the proxy was
	// attached. A fresh Transport with the proxy set before first use avoids the
	// HTTP/2-frames-on-HTTP/1.x regression seen with mihomo.
	next := newProxyTransport(u)
	c.mu.Lock()
	old := c.proxied
	if u == nil {
		c.proxyURL = ""
	} else {
		c.proxyURL = u.String()
	}
	c.proxied = next
	c.mu.Unlock()
	if old != nil {
		old.CloseIdleConnections()
	}
	return nil
}

func (c *Client) ProxyAvailable() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.proxyURL != ""
}

// Cover traffic has its own concurrency limit. Do not reserve API rate-limit
// slots for images, or retry a proxy-only request through the direct transport.
func (c *Client) Cover(req *http.Request, mode string) (*http.Response, error) {
	c.mu.Lock()
	transport := c.direct
	if mode == "proxy" {
		if c.proxyURL == "" {
			c.mu.Unlock()
			return nil, fmt.Errorf("蜜柑已指定代理，代理尚未就绪")
		}
		transport = c.proxied
	}
	c.mu.Unlock()
	return (&http.Client{Transport: transport}).Do(req)
}

func (c *Client) Do(ctx context.Context, rawURL string, opt RequestOptions) (*Response, error) {
	method := opt.Method
	if method == "" {
		method = http.MethodGet
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("URL 无效: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("仅支持 http/https 地址")
	}
	host := parsed.Host
	backoffKey := opt.SourceID
	if backoffKey == "" {
		backoffKey = host
	}

	c.mu.Lock()
	if bs := c.backoff[backoffKey]; !opt.IndependentRetry && bs != nil && time.Now().Before(bs.nextAllowed) {
		wait := time.Until(bs.nextAllowed).Round(time.Second)
		c.mu.Unlock()
		return nil, fmt.Errorf("源站退避中，%s 后重试", wait)
	}
	last := c.lastRequest[host]
	wait := time.Duration(0)
	if !last.IsZero() {
		wait = time.Until(last.Add(c.interval))
	}
	now := time.Now()
	if wait > 0 {
		now = now.Add(wait)
	}
	c.lastRequest[host] = now
	timeout := opt.Timeout
	if timeout <= 0 {
		timeout = c.defaultTimeout
	}
	maxBody := c.maxBody
	transport := c.direct
	if opt.ProxyMode == "proxy" {
		if c.proxyURL == "" {
			c.mu.Unlock()
			return nil, fmt.Errorf("该源设置为经代理访问，但代理未运行")
		}
		transport = c.proxied
	}
	c.mu.Unlock()

	if wait > 0 {
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil, ctx.Err()
		case <-t.C:
		}
	}

	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	newRequest := func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(reqCtx, method, rawURL, bytes.NewReader(opt.Body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", DefaultUserAgent)
		req.Header.Set("Accept", "*/*")
		for k, v := range opt.Headers {
			req.Header.Set(k, v)
		}
		return req, nil
	}
	req, err := newRequest()
	if err != nil {
		return nil, err
	}
	client := &http.Client{Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if opt.IndependentRetry && len(via) > 0 && (req.URL.Scheme != via[0].URL.Scheme || !strings.EqualFold(req.URL.Host, via[0].URL.Host)) {
			return fmt.Errorf("通知地址跨站重定向，请使用最终地址")
		}
		if len(via) >= 5 {
			return fmt.Errorf("重定向次数过多")
		}
		return nil
	}}
	resp, err := client.Do(req)
	if err != nil && !opt.IndependentRetry && isProtocolError(err) {
		// A broken keep-alive/proxy connection can surface as HTTP/2 bytes on
		// an HTTP/1.x transport. Drop idle connections and retry once on a new
		// connection before surfacing the error.
		client.CloseIdleConnections()
		req2, reqErr := newRequest()
		if reqErr == nil {
			req2.Close = true
			resp, err = client.Do(req2)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}
	if int64(len(body)) > maxBody {
		return nil, fmt.Errorf("响应超过大小限制")
	}
	if resp.StatusCode == 429 || resp.StatusCode == 503 || resp.StatusCode >= 500 {
		if !opt.IndependentRetry {
			c.noteFailure(backoffKey, resp.Header.Get("Retry-After"))
		}
		return &Response{Body: body, Status: resp.StatusCode, Header: resp.Header, URL: rawURL}, fmt.Errorf("源站返回 %d", resp.StatusCode)
	}
	if !opt.IndependentRetry {
		c.noteSuccess(backoffKey)
	}
	if resp.StatusCode >= 400 {
		return &Response{Body: body, Status: resp.StatusCode, Header: resp.Header, URL: rawURL}, fmt.Errorf("源站返回 %d", resp.StatusCode)
	}
	sum := sha256.Sum256(body)
	return &Response{Body: body, Status: resp.StatusCode, Header: resp.Header, Hash: hex.EncodeToString(sum[:]), URL: rawURL}, nil
}

func isProtocolError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "malformed HTTP response") ||
		strings.Contains(msg, "HTTP/1.x transport connection broken") ||
		strings.Contains(msg, "unexpected EOF") ||
		strings.Contains(msg, "server closed idle connection")
}

func (c *Client) noteFailure(key, retryAfter string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	bs := c.backoff[key]
	if bs == nil {
		bs = &backoffState{}
		c.backoff[key] = bs
	}
	bs.failures++
	delay := 5 * time.Minute
	for i := 1; i < bs.failures && delay < 6*time.Hour; i++ {
		delay *= 2
	}
	if delay > 6*time.Hour {
		delay = 6 * time.Hour
	}
	if retryAfter != "" {
		if secs, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && secs > 0 {
			if d := time.Duration(secs) * time.Second; d < 6*time.Hour {
				delay = d
			}
		} else if t, err := http.ParseTime(retryAfter); err == nil {
			if d := time.Until(t); d > 0 && d < 6*time.Hour {
				delay = d
			}
		}
	}
	bs.nextAllowed = time.Now().Add(delay)
	if c.log != nil {
		c.log.Warnf("source %s backoff %s (failures=%d)", key, delay, bs.failures)
	}
}

func (c *Client) noteSuccess(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.backoff, key)
}

func (c *Client) ResetBackoff(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.backoff, key)
}

// GetString is a convenience helper.
func (c *Client) GetString(ctx context.Context, rawURL string, opt RequestOptions) (string, error) {
	r, err := c.Do(ctx, rawURL, opt)
	if err != nil {
		return "", err
	}
	return string(r.Body), nil
}
