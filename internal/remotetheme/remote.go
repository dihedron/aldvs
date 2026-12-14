package remotetheme

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/dihedron/aldvs/pkg/theme"
)

// Options controls remote theme fetching and caching.
type Options struct {
	AllowInsecureHTTP bool
	Refresh           bool
	Offline           bool
	CacheDir          string
	HTTPClient        *http.Client
	Logger            *slog.Logger
	OnWarn            func(string)
	OnPack            func(key string, cached bool)
	IndexTimeout      time.Duration
	PackTimeout       time.Duration
}

func (o Options) logger() *slog.Logger {
	if o.Logger != nil {
		return o.Logger
	}
	return slog.Default()
}

func (o Options) warn(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if o.OnWarn != nil {
		o.OnWarn(msg)
	}
}

func (o Options) indexTimeout() time.Duration {
	if o.IndexTimeout > 0 {
		return o.IndexTimeout
	}
	return defaultIndexTime
}

func (o Options) packTimeout() time.Duration {
	if o.PackTimeout > 0 {
		return o.PackTimeout
	}
	return defaultPackTime
}

func (o Options) validate() error {
	if o.Refresh && o.Offline {
		return errors.New("--theme-refresh and --theme-offline cannot be used together")
	}
	return nil
}

// FetchIndex fetches (or loads from cache) and validates themes.json from rawURL.
// It returns the parsed index and the base directory URL for resolving entry URLs.
func FetchIndex(ctx context.Context, rawURL string, opts Options) (*theme.Index, *url.URL, error) {
	if err := opts.validate(); err != nil {
		return nil, nil, err
	}
	indexURL, baseURL, err := NormalizeIndexURL(rawURL, opts.AllowInsecureHTTP)
	if err != nil {
		return nil, nil, err
	}
	cache := openCache(opts.CacheDir)
	canon := indexURL.String()

	if opts.Offline {
		body, _, err := cache.readIndex(canon)
		if err != nil {
			return nil, nil, fmt.Errorf("offline: %s is not in cache (%w)", RedactURL(indexURL), err)
		}
		idx, err := theme.ParseIndex(bytes.NewReader(body))
		if err != nil {
			return nil, nil, fmt.Errorf("%s (cached): %w", RedactURL(indexURL), err)
		}
		return idx, baseURL, nil
	}

	var cachedBody []byte
	var meta indexMeta
	if !opts.Refresh {
		if b, m, err := cache.readIndex(canon); err == nil {
			cachedBody, meta = b, m
		}
	}

	allowLoopback := isLoopbackHost(indexURL.Hostname())
	allowHTTP := opts.AllowInsecureHTTP || (indexURL.Scheme == "http" && allowLoopback)
	client := buildHTTPClient(opts.HTTPClient, allowHTTP, allowLoopback)

	reqCtx, cancel := context.WithTimeout(ctx, opts.indexTimeout())
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, canon, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("build request for %s: %w", RedactURL(indexURL), err)
	}
	req.Header.Set("Accept", "application/json")
	if len(cachedBody) > 0 {
		if meta.ETag != "" {
			req.Header.Set("If-None-Match", meta.ETag)
		}
		if meta.LastModified != "" {
			req.Header.Set("If-Modified-Since", meta.LastModified)
		}
	}

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("fetch %s: %w", RedactURL(indexURL), err)
	}
	defer func() { _ = resp.Body.Close() }()

	opts.logger().Debug("fetched theme index",
		"url", RedactURL(indexURL),
		"status", resp.StatusCode,
		"elapsed_ms", time.Since(start).Milliseconds(),
	)

	if resp.StatusCode == http.StatusNotModified && len(cachedBody) > 0 {
		idx, err := theme.ParseIndex(bytes.NewReader(cachedBody))
		if err != nil {
			return nil, nil, fmt.Errorf("%s (cached): %w", RedactURL(indexURL), err)
		}
		return idx, baseURL, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("fetch %s: unexpected HTTP status %d", RedactURL(indexURL), resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, theme.MaxIndexBytes+1))
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", RedactURL(indexURL), err)
	}
	if int64(len(body)) > theme.MaxIndexBytes {
		return nil, nil, fmt.Errorf("%s exceeds %d bytes", RedactURL(indexURL), theme.MaxIndexBytes)
	}
	idx, err := theme.ParseIndex(bytes.NewReader(body))
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", RedactURL(indexURL), err)
	}
	if err := cache.writeIndex(canon, body, resp.Header.Get("ETag"), resp.Header.Get("Last-Modified")); err != nil {
		opts.warn("could not cache %s: %v", RedactURL(indexURL), err)
	}
	return idx, baseURL, nil
}

// FetchPack obtains, verifies (SHA-256 + manifest identity), and parses one
// theme pack described by entry. It returns the Pack and whether it was served
// from the local cache.
func FetchPack(ctx context.Context, baseURL *url.URL, entry theme.IndexEntry, opts Options) (*theme.Pack, bool, error) {
	if err := opts.validate(); err != nil {
		return nil, false, err
	}
	allowLoopback := isLoopbackHost(baseURL.Hostname())
	allowHTTP := opts.AllowInsecureHTTP || (baseURL.Scheme == "http" && allowLoopback)
	packURL, err := ResolveEntryURL(baseURL, entry.URL, allowHTTP, allowLoopback)
	if err != nil {
		return nil, false, fmt.Errorf("theme %s: %w", entry.Key(), err)
	}
	redacted := RedactURL(packURL)
	cache := openCache(opts.CacheDir)

	if !opts.Refresh {
		data, err := cache.readBlob(entry.SHA256)
		if err == nil {
			p, err := openVerifiedPack(data, redacted, entry)
			if err != nil {
				return nil, false, err
			}
			if opts.OnPack != nil {
				opts.OnPack(entry.Key(), true)
			}
			return p, true, nil
		}
		if errors.Is(err, errCacheCorrupt) {
			opts.warn("cached pack %s was corrupted and will be re-downloaded: %v", entry.Key(), err)
		}
	}

	if opts.Offline {
		return nil, false, fmt.Errorf("offline: theme %s (%s) is not in cache", entry.Key(), entry.SHA256[:12])
	}

	client := buildHTTPClient(opts.HTTPClient, allowHTTP, allowLoopback)
	reqCtx, cancel := context.WithTimeout(ctx, opts.packTimeout())
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, packURL.String(), nil)
	if err != nil {
		return nil, false, fmt.Errorf("build request for %s: %w", redacted, err)
	}

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("fetch theme %s (%s): %w", entry.Key(), redacted, err)
	}
	defer func() { _ = resp.Body.Close() }()

	opts.logger().Debug("fetched theme pack",
		"theme", entry.Key(),
		"url", redacted,
		"status", resp.StatusCode,
		"elapsed_ms", time.Since(start).Milliseconds(),
	)

	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("fetch theme %s (%s): unexpected HTTP status %d", entry.Key(), redacted, resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPackDownload+1))
	if err != nil {
		return nil, false, fmt.Errorf("read theme %s (%s): %w", entry.Key(), redacted, err)
	}
	if int64(len(data)) > maxPackDownload {
		return nil, false, fmt.Errorf("theme %s (%s) exceeds maximum pack size (%d bytes)", entry.Key(), redacted, maxPackDownload)
	}

	// Verify SHA-256 BEFORE opening the zip archive (T-RT-03).
	if err := theme.VerifySHA256(data, entry.SHA256); err != nil {
		return nil, false, fmt.Errorf("theme %s (%s): %w", entry.Key(), redacted, err)
	}

	p, err := openVerifiedPack(data, redacted, entry)
	if err != nil {
		return nil, false, err
	}

	if err := cache.writeBlob(entry.SHA256, data); err != nil {
		opts.warn("could not cache theme %s: %v", entry.Key(), err)
	}
	if opts.OnPack != nil {
		opts.OnPack(entry.Key(), false)
	}
	return p, false, nil
}

func openVerifiedPack(data []byte, redactedURL string, entry theme.IndexEntry) (*theme.Pack, error) {
	p, err := theme.OpenPackBytes(data, redactedURL)
	if err != nil {
		return nil, fmt.Errorf("theme %s: %w", entry.Key(), err)
	}
	if p.Manifest.Name != entry.Name || p.Manifest.Version.String() != entry.Version {
		return nil, fmt.Errorf("theme %s: manifest declares %s", entry.Key(), p.Manifest.Key())
	}
	return p, nil
}

// Resolve lazily fetches ref and its inheritance chain from the remote index
// at rawURL. Every non-default parent MUST exist in the same themes.json index.
func Resolve(ctx context.Context, rawURL string, ref theme.Ref, builtin *theme.Pack, opts Options) (*theme.Resolved, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}
	if ref.Name == "default" {
		if ref.Version != nil && ref.Version.String() != builtin.Manifest.Version.String() {
			return nil, fmt.Errorf("theme %s: the built-in default is version %s", ref, builtin.Manifest.Version)
		}
		return theme.MergeChain([]*theme.Pack{builtin})
	}
	idx, baseURL, err := FetchIndex(ctx, rawURL, opts)
	if err != nil {
		return nil, err
	}
	indexDisplay := RedactURL(baseURL) + theme.IndexFileName

	var chain []*theme.Pack
	var keys []string
	var from string
	cur := ref

	for {
		if cur.Name == "default" {
			if cur.Version != nil && cur.Version.String() != builtin.Manifest.Version.String() {
				return nil, fmt.Errorf("theme %q extends %q: built-in default is version %s", from, cur, builtin.Manifest.Version)
			}
			chain = append(chain, builtin)
			break
		}
		entry, err := idx.Find(cur)
		if err != nil {
			if from != "" {
				return nil, fmt.Errorf("theme %q extends %q: %w (in %s)", from, cur, err, indexDisplay)
			}
			return nil, fmt.Errorf("%w (in %s)", err, indexDisplay)
		}
		key := entry.Key()
		if slices.Contains(keys, key) {
			return nil, fmt.Errorf("theme cycle: %s", strings.Join(append(keys, key), " -> "))
		}
		if len(chain) >= theme.MaxChain {
			return nil, fmt.Errorf("theme %s extends more than %d themes", keys[0], theme.MaxChain)
		}
		pack, _, err := FetchPack(ctx, baseURL, entry, opts)
		if err != nil {
			return nil, err
		}
		chain = append(chain, pack)
		keys = append(keys, key)

		if pack.Manifest.Extends == (theme.Ref{}) {
			break
		}
		cur, from = pack.Manifest.Extends, key
	}

	slices.Reverse(chain)
	return theme.MergeChain(chain)
}
