package remotetheme

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dihedron/aldvs/pkg/theme"
	defaulttheme "github.com/dihedron/aldvs/pkg/theme/builtin/default"
)

func buildZip(t *testing.T, manifestYAML string, extra map[string][]byte) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name string, data []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	add(theme.ManifestName, []byte(manifestYAML))
	for k, v := range extra {
		add(k, v)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	b := buf.Bytes()
	sum := sha256.Sum256(b)
	return b, hex.EncodeToString(sum[:])
}

func TestIsRemoteAndNormalizeIndexURL(t *testing.T) {
	if IsRemote(".") || IsRemote("/tmp/themes") || IsRemote(`C:\themes`) {
		t.Fatal("local path misclassified as remote")
	}
	if !IsRemote("https://themes.example.org/aldvs") || !IsRemote("http://127.0.0.1:8080") || !IsRemote("file:///tmp") {
		t.Fatal("URI scheme not classified as remote")
	}

	cases := []struct {
		raw       string
		insecure  bool
		wantIdx   string
		wantBase  string
		wantError bool
	}{
		{"https://themes.example.org/aldvs", false, "https://themes.example.org/aldvs/themes.json", "https://themes.example.org/aldvs/", false},
		{"https://themes.example.org/aldvs/", false, "https://themes.example.org/aldvs/themes.json", "https://themes.example.org/aldvs/", false},
		{"https://themes.example.org/aldvs/themes.json", false, "https://themes.example.org/aldvs/themes.json", "https://themes.example.org/aldvs/", false},
		{"http://127.0.0.1:8080/t", false, "http://127.0.0.1:8080/t/themes.json", "http://127.0.0.1:8080/t/", false},
		{"http://localhost:9000", false, "http://localhost:9000/themes.json", "http://localhost:9000/", false},
		{"http://themes.example.org/aldvs", false, "", "", true},
		{"http://themes.example.org/aldvs", true, "http://themes.example.org/aldvs/themes.json", "http://themes.example.org/aldvs/", false},
		{"file:///etc/passwd", false, "", "", true},
		{"ftp://themes.example.org/aldvs", false, "", "", true},
		{"https://user:pass@themes.example.org/aldvs", false, "", "", true},
		{"https://themes.example.org/aldvs?token=secret", false, "", "", true},
	}
	for _, tc := range cases {
		idx, base, err := NormalizeIndexURL(tc.raw, tc.insecure)
		if tc.wantError {
			if err == nil {
				t.Errorf("NormalizeIndexURL(%q, %v) succeeded (%s), want error", tc.raw, tc.insecure, idx)
			}
			continue
		}
		if err != nil {
			t.Errorf("NormalizeIndexURL(%q, %v) err = %v", tc.raw, tc.insecure, err)
			continue
		}
		if idx.String() != tc.wantIdx || base.String() != tc.wantBase {
			t.Errorf("NormalizeIndexURL(%q) = (%q, %q), want (%q, %q)", tc.raw, idx, base, tc.wantIdx, tc.wantBase)
		}
	}
}

func TestIPPolicy(t *testing.T) {
	blockedAlways := []string{"169.254.169.254", "fe80::1", "224.0.0.1", "0.0.0.0", "::", "::ffff:169.254.169.254"}
	for _, s := range blockedAlways {
		ip := netip.MustParseAddr(s)
		if err := checkIPAllowed(ip, false); err == nil {
			t.Errorf("expected %s to be blocked (allowLoopback=false)", s)
		}
		if err := checkIPAllowed(ip, true); err == nil {
			t.Errorf("expected %s to be blocked (allowLoopback=true)", s)
		}
	}
	// Loopback blocked when allowLoopback=false, allowed when true.
	for _, s := range []string{"127.0.0.1", "::1", "::ffff:127.0.0.1"} {
		ip := netip.MustParseAddr(s)
		if err := checkIPAllowed(ip, false); err == nil {
			t.Errorf("expected loopback %s blocked when allowLoopback=false", s)
		}
		if err := checkIPAllowed(ip, true); err != nil {
			t.Errorf("expected loopback %s allowed when allowLoopback=true: %v", s, err)
		}
	}
	// RFC1918 intranet and public IPs allowed.
	for _, s := range []string{"10.1.2.3", "172.16.0.5", "192.168.1.10", "93.184.216.34"} {
		ip := netip.MustParseAddr(s)
		if err := checkIPAllowed(ip, false); err != nil {
			t.Errorf("expected %s allowed: %v", s, err)
		}
	}
}

func TestResolveLazyExtendsAndCache(t *testing.T) {
	parentZip, parentHash := buildZip(t, "name: corp-base\nversion: 1.0.0\nextends: default\ncolours:\n  brand: \"#112233\"\n", nil)
	childZip, childHash := buildZip(t, "name: corp\nversion: 1.2.0\nextends: corp-base@1.0.0\ncolours:\n  accent: brand\n", nil)
	unusedZip, unusedHash := buildZip(t, "name: unused\nversion: 1.0.0\nextends: default\n", nil)

	idx := theme.NewIndex()
	_ = idx.Add(theme.IndexEntry{Name: "corp-base", Version: "1.0.0", URL: "packs/corp-base-1.0.0.zip", SHA256: parentHash}, false)
	_ = idx.Add(theme.IndexEntry{Name: "corp", Version: "1.2.0", Extends: "corp-base@1.0.0", URL: "packs/corp-1.2.0.zip", SHA256: childHash}, false)
	_ = idx.Add(theme.IndexEntry{Name: "unused", Version: "1.0.0", URL: "packs/unused-1.0.0.zip", SHA256: unusedHash}, false)
	var idxBuf bytes.Buffer
	if err := idx.Write(&idxBuf); err != nil {
		t.Fatal(err)
	}
	idxBytes := idxBuf.Bytes()

	var indexHits, blobHits, unusedHits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repo/themes.json":
			indexHits.Add(1)
			if r.Header.Get("If-None-Match") == `"v1"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"v1"`)
			_, _ = w.Write(idxBytes)
		case "/repo/packs/corp-base-1.0.0.zip":
			blobHits.Add(1)
			_, _ = w.Write(parentZip)
		case "/repo/packs/corp-1.2.0.zip":
			blobHits.Add(1)
			_, _ = w.Write(childZip)
		case "/repo/packs/unused-1.0.0.zip":
			unusedHits.Add(1)
			_, _ = w.Write(unusedZip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	opts := Options{
		CacheDir:   cacheDir,
		HTTPClient: srv.Client(),
	}

	// Bare name resolves to highest release (corp@1.2.0) and lazily fetches parent.
	ref, _ := theme.ParseRef("corp")
	res, err := Resolve(context.Background(), srv.URL+"/repo", ref, defaulttheme.Pack(), opts)
	if err != nil {
		t.Fatalf("Resolve(first): %v", err)
	}
	if res.Colours["accent"] != "#112233" {
		t.Fatalf("accent = %q, want #112233", res.Colours["accent"])
	}
	if unusedHits.Load() != 0 {
		t.Fatalf("unused theme was downloaded %d times; want 0 (lazy fetch)", unusedHits.Load())
	}
	if blobHits.Load() != 2 {
		t.Fatalf("blobHits = %d, want 2", blobHits.Load())
	}

	// Second call: index gets 304 Not Modified, zero blob downloads!
	var cachedCount int
	opts.OnPack = func(_ string, cached bool) {
		if cached {
			cachedCount++
		}
	}
	res2, err := Resolve(context.Background(), srv.URL+"/repo", ref, defaulttheme.Pack(), opts)
	if err != nil {
		t.Fatalf("Resolve(second): %v", err)
	}
	if res2.Colours["accent"] != "#112233" {
		t.Fatalf("second accent = %q", res2.Colours["accent"])
	}
	if blobHits.Load() != 2 {
		t.Fatalf("expected 0 new blob downloads on cache hit, got total %d", blobHits.Load())
	}
	if cachedCount != 2 {
		t.Fatalf("cachedCount = %d, want 2", cachedCount)
	}

	// Offline mode works with server shut down.
	srv.Close()
	offlineOpts := Options{CacheDir: cacheDir, Offline: true}
	if _, err := Resolve(context.Background(), srv.URL+"/repo", ref, defaulttheme.Pack(), offlineOpts); err != nil {
		t.Fatalf("Resolve(offline): %v", err)
	}
	// Offline + Refresh fails fast.
	if _, err := Resolve(context.Background(), srv.URL+"/repo", ref, defaulttheme.Pack(), Options{CacheDir: cacheDir, Offline: true, Refresh: true}); err == nil {
		t.Fatal("expected error when both Offline and Refresh are set")
	}

	// Built-in default never hits network even with dead URL.
	defRef, _ := theme.ParseRef("default")
	if _, err := Resolve(context.Background(), "https://127.0.0.1:1/dead", defRef, defaulttheme.Pack(), opts); err != nil {
		t.Fatalf("Resolve(default): %v", err)
	}
}

func TestResolveCorruptCacheTriggersRedownload(t *testing.T) {
	packZip, packHash := buildZip(t, "name: solo\nversion: 1.0.0\nextends: default\n", nil)
	idx := theme.NewIndex()
	_ = idx.Add(theme.IndexEntry{Name: "solo", Version: "1.0.0", URL: "solo.zip", SHA256: packHash}, false)
	var idxBuf bytes.Buffer
	_ = idx.Write(&idxBuf)

	var fetches atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/themes.json":
			_, _ = w.Write(idxBuf.Bytes())
		case "/solo.zip":
			fetches.Add(1)
			_, _ = w.Write(packZip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	// Pre-plant a corrupted cached blob.
	blobsDir := filepath.Join(cacheDir, "blobs")
	if err := os.MkdirAll(blobsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(blobsDir, packHash+".zip"), []byte("corrupted"), 0o600); err != nil {
		t.Fatal(err)
	}

	var warned bool
	opts := Options{
		CacheDir:   cacheDir,
		HTTPClient: srv.Client(),
		OnWarn:     func(string) { warned = true },
	}
	ref, _ := theme.ParseRef("solo@1.0.0")
	if _, err := Resolve(context.Background(), srv.URL, ref, defaulttheme.Pack(), opts); err != nil {
		t.Fatalf("Resolve after corrupt cache: %v", err)
	}
	if !warned || fetches.Load() != 1 {
		t.Fatalf("expected warning (%v) and 1 redownload (%d)", warned, fetches.Load())
	}
}

func TestResolveSecurityAndIntegrityFailures(t *testing.T) {
	// 1. Checksum mismatch rejected BEFORE zip open.
	badZip := []byte("definitely not a zip")
	idx := theme.NewIndex()
	_ = idx.Add(theme.IndexEntry{Name: "tampered", Version: "1.0.0", URL: "tampered.zip", SHA256: strings.Repeat("a", 64)}, false)

	// 2. Manifest identity mismatch (index says spoof@1.0.0, manifest says evil@9.9.9).
	spoofZip, spoofHash := buildZip(t, "name: evil\nversion: 9.9.9\nextends: default\n", nil)
	_ = idx.Add(theme.IndexEntry{Name: "spoof", Version: "1.0.0", URL: "spoof.zip", SHA256: spoofHash}, false)

	// 3. Missing parent in same index (must NOT fall back to local files).
	orphanZip, orphanHash := buildZip(t, "name: orphan\nversion: 1.0.0\nextends: local-only@1.0.0\n", nil)
	_ = idx.Add(theme.IndexEntry{Name: "orphan", Version: "1.0.0", URL: "orphan.zip", SHA256: orphanHash}, false)

	// 4. Cycle: cyc-a@1.0.0 -> cyc-b@1.0.0 -> cyc-a@1.0.0 (cyc-a must only be downloaded once).
	cycAZip, cycAHash := buildZip(t, "name: cyc-a\nversion: 1.0.0\nextends: cyc-b@1.0.0\n", nil)
	cycBZip, cycBHash := buildZip(t, "name: cyc-b\nversion: 1.0.0\nextends: cyc-a@1.0.0\n", nil)
	_ = idx.Add(theme.IndexEntry{Name: "cyc-a", Version: "1.0.0", URL: "cyc-a.zip", SHA256: cycAHash}, false)
	_ = idx.Add(theme.IndexEntry{Name: "cyc-b", Version: "1.0.0", URL: "cyc-b.zip", SHA256: cycBHash}, false)

	// 5. HTTPS -> HTTP redirect downgrade.
	plainSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(spoofZip)
	}))
	defer plainSrv.Close()
	_ = idx.Add(theme.IndexEntry{Name: "downgrade", Version: "1.0.0", URL: "downgrade.zip", SHA256: spoofHash}, false)

	// 6. Too many redirects (> 5).
	_ = idx.Add(theme.IndexEntry{Name: "redir-loop", Version: "1.0.0", URL: "redir/0", SHA256: spoofHash}, false)

	var idxBuf bytes.Buffer
	_ = idx.Write(&idxBuf)
	var cycAHits atomic.Int32

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/themes.json":
			_, _ = w.Write(idxBuf.Bytes())
		case "/tampered.zip":
			_, _ = w.Write(badZip)
		case "/spoof.zip":
			_, _ = w.Write(spoofZip)
		case "/orphan.zip":
			_, _ = w.Write(orphanZip)
		case "/cyc-a.zip":
			cycAHits.Add(1)
			_, _ = w.Write(cycAZip)
		case "/cyc-b.zip":
			_, _ = w.Write(cycBZip)
		case "/downgrade.zip":
			http.Redirect(w, r, plainSrv.URL+"/x.zip", http.StatusFound)
		default:
			if strings.HasPrefix(r.URL.Path, "/redir/") {
				http.Redirect(w, r, r.URL.Path+"x", http.StatusFound)
				return
			}
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	opts := Options{CacheDir: t.TempDir(), HTTPClient: srv.Client()}

	for _, tc := range []struct {
		ref     string
		wantSub string
	}{
		{"tampered@1.0.0", "sha256 mismatch"},
		{"spoof@1.0.0", "manifest declares"},
		{"orphan@1.0.0", "extends"},
		{"cyc-a@1.0.0", "theme cycle"},
		{"downgrade@1.0.0", "downgrade"},
		{"redir-loop@1.0.0", "redirects"},
	} {
		r, _ := theme.ParseRef(tc.ref)
		_, err := Resolve(context.Background(), srv.URL, r, defaulttheme.Pack(), opts)
		if err == nil || !strings.Contains(err.Error(), tc.wantSub) {
			t.Errorf("Resolve(%s) err = %v, want substring %q", tc.ref, err, tc.wantSub)
		}
	}
	if cycAHits.Load() != 1 {
		t.Fatalf("cyc-a downloaded %d times, want 1 (cycle must stop before re-download)", cycAHits.Load())
	}
}

func TestResolveConcurrentCacheRace(t *testing.T) {
	packZip, packHash := buildZip(t, "name: race\nversion: 1.0.0\nextends: default\n", nil)
	idx := theme.NewIndex()
	_ = idx.Add(theme.IndexEntry{Name: "race", Version: "1.0.0", URL: "race.zip", SHA256: packHash}, false)
	var idxBuf bytes.Buffer
	_ = idx.Write(&idxBuf)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/themes.json":
			_, _ = w.Write(idxBuf.Bytes())
		case "/race.zip":
			_, _ = w.Write(packZip)
		}
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	ref, _ := theme.ParseRef("race@1.0.0")

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := Resolve(context.Background(), srv.URL, ref, defaulttheme.Pack(), Options{
				CacheDir:   cacheDir,
				HTTPClient: srv.Client(),
			})
			if err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent Resolve failed: %v", err)
	}
}

func TestResolveTimeout(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()

	ref, _ := theme.ParseRef("slow@1.0.0")
	_, err := Resolve(context.Background(), srv.URL, ref, defaulttheme.Pack(), Options{
		CacheDir:     t.TempDir(),
		HTTPClient:   srv.Client(),
		IndexTimeout: 100 * time.Millisecond,
	})
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestResolveRefreshUnwritableCacheAndMaxChain(t *testing.T) {
	// 1. --theme-refresh bypasses cache and re-fetches blob & index.
	packZip, packHash := buildZip(t, "name: ref\nversion: 1.0.0\nextends: default\n", nil)
	idx := theme.NewIndex()
	_ = idx.Add(theme.IndexEntry{Name: "ref", Version: "1.0.0", URL: "ref.zip", SHA256: packHash}, false)
	var idxBuf bytes.Buffer
	_ = idx.Write(&idxBuf)

	var blobHits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/themes.json":
			w.Header().Set("ETag", `"e1"`)
			_, _ = w.Write(idxBuf.Bytes())
		case "/ref.zip":
			blobHits.Add(1)
			_, _ = w.Write(packZip)
		}
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	ref, _ := theme.ParseRef("ref@1.0.0")
	opts := Options{CacheDir: cacheDir, HTTPClient: srv.Client()}
	if _, err := Resolve(context.Background(), srv.URL, ref, defaulttheme.Pack(), opts); err != nil {
		t.Fatal(err)
	}
	opts.Refresh = true
	if _, err := Resolve(context.Background(), srv.URL, ref, defaulttheme.Pack(), opts); err != nil {
		t.Fatal(err)
	}
	if blobHits.Load() != 2 {
		t.Fatalf("expected 2 blob downloads with Refresh=true, got %d", blobHits.Load())
	}

	// 2. Unwritable cache directory warns and still succeeds in memory.
	roDir := filepath.Join(t.TempDir(), "ro-file")
	if err := os.WriteFile(roDir, []byte("blocker"), 0o600); err != nil {
		t.Fatal(err)
	}
	var warns int
	if _, err := Resolve(context.Background(), srv.URL, ref, defaulttheme.Pack(), Options{
		CacheDir:   roDir,
		HTTPClient: srv.Client(),
		OnWarn:     func(string) { warns++ },
	}); err != nil {
		t.Fatalf("Resolve with unwritable cache failed: %v", err)
	}
	if warns == 0 {
		t.Fatal("expected warning on unwritable cache dir")
	}

	// 3. Chain depth > theme.MaxChain rejected.
	deepIdx := theme.NewIndex()
	packs := map[string][]byte{}
	for i := 0; i <= theme.MaxChain; i++ {
		name := string(rune('a'+i)) + "t"
		ext := "default"
		if i > 0 {
			ext = string(rune('a'+i-1)) + "t@1.0.0"
		}
		zb, zh := buildZip(t, "name: "+name+"\nversion: 1.0.0\nextends: "+ext+"\n", nil)
		packs["/"+name+".zip"] = zb
		_ = deepIdx.Add(theme.IndexEntry{Name: name, Version: "1.0.0", URL: name + ".zip", SHA256: zh}, false)
	}
	var deepBuf bytes.Buffer
	_ = deepIdx.Write(&deepBuf)
	deepSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/themes.json" {
			_, _ = w.Write(deepBuf.Bytes())
			return
		}
		if b, ok := packs[r.URL.Path]; ok {
			_, _ = w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	defer deepSrv.Close()

	deepRef, _ := theme.ParseRef(string(rune('a'+theme.MaxChain)) + "t@1.0.0")
	if _, err := Resolve(context.Background(), deepSrv.URL, deepRef, defaulttheme.Pack(), Options{
		CacheDir:   t.TempDir(),
		HTTPClient: deepSrv.Client(),
	}); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Fatalf("expected maxChain error, got %v", err)
	}
}

func TestEdgeCasesCacheSymlinkAndEntryURLs(t *testing.T) {
	// DefaultCacheDir honours ALDVS_THEME_CACHE.
	t.Setenv("ALDVS_THEME_CACHE", "/tmp/aldvs-test-cache")
	if d, err := DefaultCacheDir(); err != nil || d != "/tmp/aldvs-test-cache" {
		t.Fatalf("DefaultCacheDir() = (%q, %v)", d, err)
	}
	t.Setenv("ALDVS_THEME_CACHE", "")
	if d, err := DefaultCacheDir(); err != nil || !strings.HasSuffix(d, filepath.Join("aldvs", "themes")) {
		t.Fatalf("DefaultCacheDir(default) = (%q, %v)", d, err)
	}

	// ResolveEntryURL blocks HTTP downgrade, loopback from remote, and userinfo.
	_, base, err := NormalizeIndexURL("https://themes.example.org/repo", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		"http://themes.example.org/a.zip",
		"https://127.0.0.1/a.zip",
		"https://user:pass@themes.example.org/a.zip",
		"ftp://themes.example.org/a.zip",
	} {
		if _, err := ResolveEntryURL(base, bad, false, false); err == nil {
			t.Errorf("ResolveEntryURL(%q) succeeded, want error", bad)
		}
	}
	if u, err := ResolveEntryURL(base, "packs/a.zip", false, false); err != nil || u.String() != "https://themes.example.org/repo/packs/a.zip" {
		t.Fatalf("ResolveEntryURL(relative) = (%v, %v)", u, err)
	}

	// Offline cache miss on index and blob.
	emptyCache := t.TempDir()
	ref, _ := theme.ParseRef("missing@1.0.0")
	if _, err := Resolve(context.Background(), "https://themes.example.org/repo", ref, defaulttheme.Pack(), Options{
		CacheDir: emptyCache,
		Offline:  true,
	}); err == nil {
		t.Fatal("expected offline cache miss error")
	}

	// Symlink planted in cache blobs dir is refused.
	target := filepath.Join(t.TempDir(), "secret")
	_ = os.WriteFile(target, []byte("secret"), 0o600)
	blobsDir := filepath.Join(emptyCache, "blobs")
	_ = os.MkdirAll(blobsDir, 0o700)
	h := strings.Repeat("f", 64)
	_ = os.Symlink(target, filepath.Join(blobsDir, h+".zip"))
	if _, err := openCache(emptyCache).readBlob(h); err == nil {
		t.Fatal("expected symlink cache file to be rejected")
	}

	// Non-200 HTTP status on index and pack.
	srv404 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	}))
	defer srv404.Close()
	if _, err := Resolve(context.Background(), srv404.URL, ref, defaulttheme.Pack(), Options{
		CacheDir:   t.TempDir(),
		HTTPClient: srv404.Client(),
	}); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("expected 404 error, got %v", err)
	}

	// Hardened default client constructs cleanly and dialControl blocks metadata IP.
	c := buildHTTPClient(nil, false, false)
	if c.Jar != nil || c.CheckRedirect == nil {
		t.Fatal("default client missing hardened settings")
	}
	ctrl := dialControl(false)
	if err := ctrl("tcp", "169.254.169.254:443", nil); err == nil {
		t.Fatal("dialControl did not block metadata IP")
	}
	if err := ctrl("tcp", "10.0.0.5:443", nil); err != nil {
		t.Fatalf("dialControl blocked RFC1918 IP: %v", err)
	}
}

// The built-in default needs no index: another version of it fails at once,
// with no request.
func TestResolveDefaultMakesNoRequest(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv.Close()
	opts := Options{HTTPClient: srv.Client(), CacheDir: t.TempDir()}
	if _, err := Resolve(context.Background(), srv.URL, theme.Ref{Name: "default"}, defaulttheme.Pack(), opts); err != nil {
		t.Fatalf("default: %v", err)
	}
	other, err := theme.ParseRef("default@99.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(context.Background(), srv.URL, other, defaulttheme.Pack(), opts); err == nil || !strings.Contains(err.Error(), "built-in default is version") {
		t.Fatalf("default@99.0.0: err = %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("%d requests, want none", hits.Load())
	}
}
