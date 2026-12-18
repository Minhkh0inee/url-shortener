package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"
)

const (
	CGNAT         = "100.64.0.0/10"
	THIS_NETWORK  = "0.0.0.0/8"
	IETF_PROTOCOL = "192.0.0.0/24"
	BENCHMARK     = "198.18.0.0/15"
	RESERVED_IP   = "240.0.0.0/4"
)

func IsSafeIP(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)

	if !ok {
		return false
	}

	addr = addr.Unmap()

	if !addr.IsValid() || addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalMulticast() || addr.IsLinkLocalUnicast() || addr.IsInterfaceLocalMulticast() || addr.IsUnspecified() {
		return false
	}

	cgnat := netip.MustParsePrefix(CGNAT)
	if cgnat.Contains(addr) {
		return false
	}

	reservedV4 := []netip.Prefix{
		netip.MustParsePrefix(THIS_NETWORK),
		netip.MustParsePrefix(IETF_PROTOCOL),
		netip.MustParsePrefix(BENCHMARK),
		netip.MustParsePrefix(RESERVED_IP),
	}

	if addr.Is4() {
		for _, p := range reservedV4 {
			if p.Contains(addr) {
				return false
			}
		}
	}

	return addr.IsGlobalUnicast()

}

func NewSafeHTTPClient(timeout time.Duration, maxRedirects int) *http.Client {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           makeDialContext(dialer),
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: timeout,
		MaxIdleConns:          100,
		ForceAttemptHTTP2:     true,
	}

	return &http.Client{
		Timeout:       timeout,
		Transport:     transport,
		CheckRedirect: makeCheckRedirect(maxRedirects),
	}
}

func SafeGet(ctx context.Context, client *http.Client, rawURL string, maxBytes int64) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, errors.New("Invalid URL")
	}

	if ip := net.ParseIP(u.Hostname()); ip != nil && !IsSafeIP(ip) {
		return nil, errors.New("Unsafe target ip")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "UrlShortenerBot/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	limited := io.LimitReader(resp.Body, maxBytes)
	return io.ReadAll(limited)
}

func makeDialContext(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}

		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, errors.New("no IP resolved")
		}

		var lastErr error
		for _, ipAddr := range ips {
			if !IsSafeIP(ipAddr.IP) {
				return nil, fmt.Errorf("blocked unsafe IP %s for host %s", ipAddr.IP, host)
			}
			target := net.JoinHostPort(ipAddr.IP.String(), port)
			conn, err := dialer.DialContext(ctx, network, target)
			if err == nil {
				return conn, nil
			}

			lastErr = err
		}
		return nil, lastErr
	}

}

func makeCheckRedirect(maxRedirects int) func(req *http.Request, via []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errors.New("too many redirects")
		}

		if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
			return errors.New("unsupported redirect scheme")
		}

		return nil
	}
}
