package metadata

import (
	"context"
	"errors"
	"net"
	"net/url"
	"time"

	"github.com/Enfana5780/anime-rss/internal/httpclient"
)

func (b *Bangumi) SetConnectionMode(mode string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.proxyMode = mode
	b.unreachable = nil
}

func (b *Bangumi) ConnectionMode() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.proxyMode == "direct" || b.proxyMode == "proxy" {
		return b.proxyMode
	}
	return "auto"
}

// Auto is restricted to public Bangumi hosts. User-defined API endpoints
// may be on a private network, so only use a proxy on explicit selection.
func (b *Bangumi) routes(raw string) []string {
	mode := b.ConnectionMode()
	if mode != "auto" {
		return []string{mode}
	}
	u, err := url.Parse(raw)
	if err == nil && u.Scheme == "https" && (u.Host == "api.bgm.tv" || u.Host == "bangumi.tv" || u.Host == "bgm.tv") && b.Client.ProxyAvailable() {
		return []string{"proxy", "direct"}
	}
	return []string{"direct"}
}

func IsNetworkFailure(err error) bool {
	var netErr net.Error
	var dns *net.DNSError
	var op *net.OpError
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &dns) || errors.As(err, &op) || (errors.As(err, &netErr) && netErr.Timeout())
}

type routeFailure struct {
	until time.Time
	err   error
}

// Avoid waiting for the same unreachable host on every subscription in a
// batch. Never use a circuit-breaker entry as proof of a season length.
func (b *Bangumi) request(ctx context.Context, raw string, opt httpclient.RequestOptions) (*httpclient.Response, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	var last error
	for _, route := range b.routes(raw) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		key := route + "|" + u.Host
		b.mu.RLock()
		failure := b.unreachable[key]
		b.mu.RUnlock()
		if time.Now().Before(failure.until) {
			last = failure.err
			continue
		}
		opt.ProxyMode = route
		resp, err := b.Client.Do(ctx, raw, opt)
		if err == nil || !IsNetworkFailure(err) || ctx.Err() != nil {
			return resp, err
		}
		last = err
		b.mu.Lock()
		if b.unreachable == nil {
			b.unreachable = map[string]routeFailure{}
		}
		b.unreachable[key] = routeFailure{time.Now().Add(time.Minute), err}
		b.mu.Unlock()
	}
	return nil, last
}
