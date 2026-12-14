// Package remotetheme fetches, verifies, and caches theme packs from remote
// HTTP(S) repositories described by a themes.json index.
package remotetheme

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/dihedron/aldvs/pkg/theme"
)

const (
	maxRedirects       = 5
	defaultIndexTime   = 30 * time.Second
	defaultPackTime    = 120 * time.Second
	defaultDialTimeout = 10 * time.Second
	defaultTLSTimeout  = 10 * time.Second
	defaultHdrTimeout  = 15 * time.Second
	maxPackDownload    = 256 << 20 // matches pkg/theme maxPackBytes
)

var schemeRx = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*://`)

// IsRemote reports whether raw looks like a URL (has an explicit URI scheme)
// rather than a local filesystem path.
func IsRemote(raw string) bool {
	return schemeRx.MatchString(strings.TrimSpace(raw))
}

// isLoopbackHost reports whether host is localhost or a loopback IP address.
func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(h)
	if err != nil {
		return false
	}
	return ip.Unmap().IsLoopback()
}

// RedactURL returns scheme://host/path without userinfo, query, or fragment.
func RedactURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	return u.Scheme + "://" + u.Host + u.Path
}

// NormalizeIndexURL validates a remote --theme-dir value and returns the
// canonical themes.json index URL and the base directory URL used to resolve
// relative entry URLs.
func NormalizeIndexURL(raw string, allowInsecureHTTP bool) (indexURL, baseURL *url.URL, err error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, nil, fmt.Errorf("invalid theme repository URL %q: %w", raw, err)
	}
	if u.User != nil {
		return nil, nil, fmt.Errorf("theme repository URL must not contain credentials")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, nil, fmt.Errorf("theme repository URL %s must not contain query or fragment components", RedactURL(u))
	}
	if u.Host == "" {
		return nil, nil, fmt.Errorf("theme repository URL %q has no host", raw)
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !isLoopbackHost(u.Hostname()) && !allowInsecureHTTP {
			return nil, nil, fmt.Errorf("refusing cleartext HTTP theme repository %s: use https:// or pass --allow-insecure-http", RedactURL(u))
		}
	default:
		return nil, nil, fmt.Errorf("unsupported theme repository scheme %q: use https://", u.Scheme)
	}

	idx := *u
	base := *u
	suffix := "/" + theme.IndexFileName
	if strings.HasSuffix(u.Path, suffix) {
		base.Path = strings.TrimSuffix(u.Path, theme.IndexFileName)
		if base.Path == "" {
			base.Path = "/"
		}
	} else {
		basePath := strings.TrimRight(u.Path, "/") + "/"
		base.Path = basePath
		idx.Path = basePath + theme.IndexFileName
	}
	return &idx, &base, nil
}

// ResolveEntryURL resolves an entry's url field against baseURL and enforces
// scheme, credential, and loopback policies.
func ResolveEntryURL(baseURL *url.URL, entryURL string, allowHTTP, allowLoopback bool) (*url.URL, error) {
	ref, err := url.Parse(strings.TrimSpace(entryURL))
	if err != nil {
		return nil, fmt.Errorf("invalid theme pack url %q: %w", entryURL, err)
	}
	if ref.User != nil {
		return nil, fmt.Errorf("theme pack url must not contain credentials")
	}
	resolved := baseURL.ResolveReference(ref)
	if resolved.User != nil {
		return nil, fmt.Errorf("theme pack url must not contain credentials")
	}
	switch resolved.Scheme {
	case "https":
	case "http":
		if !allowHTTP && (!allowLoopback || !isLoopbackHost(resolved.Hostname())) {
			return nil, fmt.Errorf("refusing protocol downgrade to cleartext HTTP %s", RedactURL(resolved))
		}
	default:
		return nil, fmt.Errorf("unsupported theme pack scheme %q", resolved.Scheme)
	}
	if !allowLoopback && isLoopbackHost(resolved.Hostname()) {
		return nil, fmt.Errorf("refusing loopback target %s from non-loopback repository", RedactURL(resolved))
	}
	return resolved, nil
}

// checkIPAllowed enforces the SSRF IP policy (T-RT-02):
// always block link-local/metadata (169.254.0.0/16, fe80::/10), multicast, and
// unspecified addresses; block loopback unless allowLoopback is true; allow
// RFC1918 intranet and public addresses.
func checkIPAllowed(addr netip.Addr, allowLoopback bool) error {
	ip := addr.Unmap()
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return fmt.Errorf("refusing connection to disallowed address %s", ip)
	}
	if !allowLoopback && ip.IsLoopback() {
		return fmt.Errorf("refusing connection to loopback address %s", ip)
	}
	return nil
}

func dialControl(allowLoopback bool) func(network, address string, c syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return fmt.Errorf("parse dial address %q: %w", address, err)
		}
		addr, err := netip.ParseAddr(host)
		if err != nil {
			return fmt.Errorf("parse dial IP %q: %w", host, err)
		}
		return checkIPAllowed(addr, allowLoopback)
	}
}

func redirectGuard(allowHTTP, allowLoopback bool) func(req *http.Request, via []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return fmt.Errorf("stopped after %d redirects", maxRedirects)
		}
		if req.URL.User != nil {
			return errors.New("refusing redirect with credentials")
		}
		prev := via[len(via)-1].URL
		if prev.Scheme == "https" && req.URL.Scheme != "https" {
			return fmt.Errorf("refusing HTTPS to %s redirect downgrade to %s", req.URL.Scheme, RedactURL(req.URL))
		}
		switch req.URL.Scheme {
		case "https":
		case "http":
			if !allowHTTP && (!allowLoopback || !isLoopbackHost(req.URL.Hostname())) {
				return fmt.Errorf("refusing redirect to cleartext HTTP %s", RedactURL(req.URL))
			}
		default:
			return fmt.Errorf("refusing redirect to unsupported scheme %q", req.URL.Scheme)
		}
		if !allowLoopback && isLoopbackHost(req.URL.Hostname()) {
			return fmt.Errorf("refusing redirect to loopback host %s", RedactURL(req.URL))
		}
		return nil
	}
}

func buildHTTPClient(base *http.Client, allowHTTP, allowLoopback bool) *http.Client {
	if base != nil {
		cp := *base
		cp.Jar = nil
		cp.CheckRedirect = redirectGuard(allowHTTP, allowLoopback)
		return &cp
	}
	dialer := &net.Dialer{
		Timeout:   defaultDialTimeout,
		KeepAlive: 30 * time.Second,
		Control:   dialControl(allowLoopback),
	}
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   defaultTLSTimeout,
		ResponseHeaderTimeout: defaultHdrTimeout,
		IdleConnTimeout:       30 * time.Second,
	}
	return &http.Client{
		Transport:     tr,
		Jar:           nil,
		CheckRedirect: redirectGuard(allowHTTP, allowLoopback),
	}
}
