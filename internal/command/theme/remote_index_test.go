package theme

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func packLocalDir(t *testing.T, dir, name, manifest string) string {
	t.Helper()
	src := filepath.Join(dir, name+"-src")
	if err := os.MkdirAll(filepath.Join(src, "fonts"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "theme.yaml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	env, out, _ := realEnv(t)
	pk := Pack{Output: dir}
	pk.Args.Dir = src
	pk.SetEnv(env)
	if err := pk.Execute(nil); err != nil {
		t.Fatalf("pack %s: %v", name, err)
	}
	return strings.TrimSpace(out.String())
}

func TestIndexLifecycleAndRemoteCommands(t *testing.T) {
	repoDir := t.TempDir()
	baseZip := packLocalDir(t, repoDir, "base", "name: corp-base\nversion: 1.0.0\ndescription: Base corporate\nextends: default\ncolours:\n  brand: \"#112233\"\n")
	kidZip := packLocalDir(t, repoDir, "kid", "name: corp\nversion: 1.2.0\ndescription: Corporate child\nextends: corp-base@1.0.0\ncolours:\n  accent: brand\npdf:\n  text:\n    colour: accent\n")
	indexPath := filepath.Join(repoDir, "themes.json")

	// 1. index init + overwrite refusal + --force
	env, out, errb := realEnv(t)
	initCmd := IndexInit{Output: indexPath}
	initCmd.SetEnv(env)
	if err := initCmd.Execute(nil); err != nil {
		t.Fatalf("index init: %v", err)
	}
	if err := initCmd.Execute(nil); err == nil {
		t.Fatal("expected overwrite refusal without --force")
	}
	initCmd.Force = true
	if err := initCmd.Execute(nil); err != nil {
		t.Fatalf("index init --force: %v", err)
	}
	if st, err := os.Stat(indexPath); err != nil || st.Mode().Perm()&0o044 != 0o044 {
		t.Fatalf("a web server must be able to read %s: %v %v", indexPath, st.Mode(), err)
	}

	// 2. index add child first (warns about missing parent), then add parent.
	addCmd := IndexAdd{Index: indexPath}
	addCmd.Args.Pack = kidZip
	addCmd.SetEnv(env)
	if err := addCmd.Execute(nil); err != nil {
		t.Fatalf("index add kid: %v", err)
	}
	if !strings.Contains(errb.String(), "not yet in") {
		t.Errorf("expected missing-parent warning, stderr=%q", errb.String())
	}

	// Duplicate without force fails; with force succeeds.
	if err := addCmd.Execute(nil); err == nil {
		t.Fatal("expected duplicate add error")
	}
	addCmd.Force = true
	if err := addCmd.Execute(nil); err != nil {
		t.Fatalf("index add --force: %v", err)
	}

	addParent := IndexAdd{Index: indexPath}
	addParent.Args.Pack = baseZip
	addParent.SetEnv(env)
	if err := addParent.Execute(nil); err != nil {
		t.Fatalf("index add base: %v", err)
	}

	// 3. index list (local, verbose)
	out.Reset()
	listIdx := IndexList{Index: indexPath, Verbose: true}
	listIdx.SetEnv(env)
	if err := listIdx.Execute(nil); err != nil {
		t.Fatalf("index list: %v", err)
	}
	if !strings.Contains(out.String(), "corp@1.2.0") || !strings.Contains(out.String(), "corp-base@1.0.0") {
		t.Fatalf("unexpected index list:\n%s", out.String())
	}

	// 4. index check --verify-files (clean)
	out.Reset()
	chkIdx := IndexCheck{Index: indexPath, VerifyFiles: true}
	chkIdx.SetEnv(env)
	if err := chkIdx.Execute(nil); err != nil {
		t.Fatalf("index check --verify-files: %v (stderr=%s)", err, errb.String())
	}

	// 5. index remove refuses parent while child extends it; works after child removed.
	rmParent := IndexRemove{Index: indexPath}
	rmParent.Args.Theme = "corp-base@1.0.0"
	rmParent.SetEnv(env)
	if err := rmParent.Execute(nil); err == nil {
		t.Fatal("expected refusal removing parent extended by child")
	}
	rmChild := IndexRemove{Index: indexPath}
	rmChild.Args.Theme = "corp@1.2.0"
	rmChild.SetEnv(env)
	if err := rmChild.Execute(nil); err != nil {
		t.Fatalf("index remove child: %v", err)
	}
	if err := rmParent.Execute(nil); err != nil {
		t.Fatalf("index remove parent: %v", err)
	}

	// 6. index build rebuilds themes.json from repoDir.
	buildCmd := IndexBuild{Output: indexPath, Force: true}
	buildCmd.Args.Dir = repoDir
	buildCmd.SetEnv(env)
	if err := buildCmd.Execute(nil); err != nil {
		t.Fatalf("index build: %v", err)
	}

	// 7. Serve repoDir over HTTPS and test theme list, theme show, theme check, theme index list/check --verify-remote!
	srv := httptest.NewTLSServer(http.FileServer(http.Dir(repoDir)))
	defer srv.Close()

	renv, rout, rerr := realEnv(t)
	renv.HTTPClient = srv.Client()
	renv.ThemeCacheDir = t.TempDir()

	// theme list (remote)
	tlist := List{}
	tlist.ThemeDir = srv.URL
	tlist.SetEnv(renv)
	if err := tlist.Execute(nil); err != nil {
		t.Fatalf("theme list remote: %v", err)
	}
	if !strings.Contains(rout.String(), "default@0.0.0\tbuilt-in") || !strings.Contains(rout.String(), "corp@1.2.0\tremote") {
		t.Fatalf("theme list remote:\n%s", rout.String())
	}

	// theme list (local)
	rout.Reset()
	tlist.ThemeDir = repoDir
	if err := tlist.Execute(nil); err != nil {
		t.Fatalf("theme list local: %v", err)
	}
	if !strings.Contains(rout.String(), "corp@1.2.0\tdirectory") {
		t.Fatalf("theme list local:\n%s", rout.String())
	}

	// theme show (remote)
	rout.Reset()
	showCmd := Show{}
	showCmd.ThemeDir = srv.URL
	showCmd.Args.Theme = "corp@1.2.0"
	showCmd.SetEnv(renv)
	if err := showCmd.Execute(nil); err != nil {
		t.Fatalf("theme show remote: %v (%s)", err, rerr.String())
	}
	if !strings.Contains(rout.String(), `brand: "#112233"  # corp-base@1.0.0`) || !strings.Contains(rout.String(), `accent: brand  # corp@1.2.0`) {
		t.Fatalf("theme show remote output missing colours:\n%s", rout.String())
	}

	// theme check (remote ref)
	rout.Reset()
	rerr.Reset()
	ck := Check{Format: "pdf"}
	ck.ThemeDir = srv.URL
	ck.Args.Files = []string{"corp@1.2.0"}
	ck.SetEnv(renv)
	if err := ck.Execute(nil); err != nil {
		t.Fatalf("theme check remote: %v (%s)", err, rerr.String())
	}
	if !strings.Contains(rout.String(), "corp@1.2.0: ok") {
		t.Fatalf("theme check remote stdout=%q", rout.String())
	}

	// theme index list + check --verify-remote
	rout.Reset()
	rerr.Reset()
	rIdxList := IndexList{Index: srv.URL}
	rIdxList.SetEnv(renv)
	if err := rIdxList.Execute(nil); err != nil {
		t.Fatalf("theme index list remote: %v", err)
	}
	if !strings.Contains(rout.String(), "corp@1.2.0") {
		t.Fatalf("theme index list remote stdout=%q", rout.String())
	}

	rout.Reset()
	rerr.Reset()
	rIdxCheck := IndexCheck{Index: srv.URL, VerifyRemote: true}
	rIdxCheck.SetEnv(renv)
	if err := rIdxCheck.Execute(nil); err != nil {
		t.Fatalf("theme index check --verify-remote: %v (%s)", err, rerr.String())
	}
	if !strings.Contains(rout.String(), "ok (2 themes)") {
		t.Fatalf("theme index check stdout=%q", rout.String())
	}

	// Tampered local file caught by index check --verify-files.
	raw, _ := os.ReadFile(baseZip)
	if err := os.WriteFile(baseZip, append(bytes.Clone(raw), 'X'), 0o600); err != nil {
		t.Fatal(err)
	}
	chkFail := IndexCheck{Index: indexPath, VerifyFiles: true}
	chkFail.SetEnv(env)
	if err := chkFail.Execute(nil); err == nil {
		t.Fatal("expected index check --verify-files to fail after tampering zip")
	}

	// Flag validation and error branches.
	badBase := IndexBuild{BaseURL: "ftp://bad.example.org"}
	badBase.Args.Dir = repoDir
	badBase.SetEnv(env)
	if err := badBase.Execute(nil); err == nil {
		t.Fatal("expected error for invalid --base-url scheme")
	}

	bothURL := IndexAdd{Index: indexPath, URL: "a.zip", BaseURL: "https://example.org"}
	bothURL.Args.Pack = kidZip
	bothURL.SetEnv(env)
	if err := bothURL.Execute(nil); err == nil {
		t.Fatal("expected error when both --url and --base-url are set")
	}

	// Valid --base-url on index build (into a separate output file).
	buildDir := t.TempDir()
	_ = packLocalDir(t, buildDir, "solo", "name: solo\nversion: 1.0.0\nextends: default\n")
	baseIdxOut := filepath.Join(buildDir, "custom.json")
	buildWithBase := IndexBuild{Output: baseIdxOut, BaseURL: "https://cdn.example.org/themes"}
	buildWithBase.Args.Dir = buildDir
	buildWithBase.SetEnv(env)
	if err := buildWithBase.Execute(nil); err != nil {
		t.Fatalf("index build --base-url: %v", err)
	}
	b, err := os.ReadFile(baseIdxOut)
	if err != nil || !strings.Contains(string(b), "https://cdn.example.org/themes/solo-1.0.0.zip") {
		t.Fatalf("unexpected built index: %v\n%s", err, b)
	}

	// --verify-remote on local file and --verify-files on remote URL fail clearly.
	badVerify1 := IndexCheck{Index: baseIdxOut, VerifyRemote: true}
	badVerify1.SetEnv(env)
	if err := badVerify1.Execute(nil); err == nil {
		t.Fatal("expected error for --verify-remote on local index")
	}
	badVerify2 := IndexCheck{Index: srv.URL, VerifyFiles: true}
	badVerify2.SetEnv(renv)
	if err := badVerify2.Execute(nil); err == nil {
		t.Fatal("expected error for --verify-files on remote index")
	}

	// theme check on missing remote ref fails cleanly.
	ckMissing := Check{Format: "pdf"}
	ckMissing.ThemeDir = srv.URL
	ckMissing.Args.Files = []string{"nonexistent@1.0.0"}
	ckMissing.SetEnv(renv)
	if err := ckMissing.Execute(nil); err == nil {
		t.Fatal("expected error checking missing remote theme")
	}

	// index build rejects directory with broken extends closure.
	brokenDir := t.TempDir()
	_ = packLocalDir(t, brokenDir, "dangling", "name: dangling\nversion: 1.0.0\nextends: missing-parent@1.0.0\n")
	buildBroken := IndexBuild{}
	buildBroken.Args.Dir = brokenDir
	buildBroken.SetEnv(env)
	if err := buildBroken.Execute(nil); err == nil {
		t.Fatal("expected index build to fail on missing parent closure")
	}

	// index add with explicit --url and --base-url on separate index.
	customIdx := filepath.Join(t.TempDir(), "idx.json")
	ci := IndexInit{Output: customIdx}
	ci.SetEnv(env)
	if err := ci.Execute(nil); err != nil {
		t.Fatal(err)
	}
	soloZip := filepath.Join(buildDir, "solo-1.0.0.zip")
	addURL := IndexAdd{Index: customIdx, URL: "https://cdn.example.org/blobs/solo.zip"}
	addURL.Args.Pack = soloZip
	addURL.SetEnv(env)
	if err := addURL.Execute(nil); err != nil {
		t.Fatalf("index add --url: %v", err)
	}
	// Check non-zip pack rejected.
	addBad := IndexAdd{Index: customIdx}
	addBad.Args.Pack = buildDir
	addBad.SetEnv(env)
	if err := addBad.Execute(nil); err == nil {
		t.Fatal("expected error adding a directory instead of a .zip")
	}
	// Check invalid --base-url with credentials rejected.
	addCred := IndexAdd{Index: customIdx, BaseURL: "https://user:pass@example.org/themes"}
	addCred.Args.Pack = soloZip
	addCred.SetEnv(env)
	if err := addCred.Execute(nil); err == nil {
		t.Fatal("expected error for --base-url with credentials")
	}
	// Check remote check fails when remote zip is broken (missing font file).
	badFontDir := t.TempDir()
	_ = packLocalDir(t, badFontDir, "badfont", "name: badfont\nversion: 1.0.0\nextends: default\nfonts:\n  f: missing.ttf\n")
	bfBuild := IndexBuild{Force: true}
	bfBuild.Args.Dir = badFontDir
	bfBuild.SetEnv(env)
	if err := bfBuild.Execute(nil); err != nil {
		t.Fatal(err)
	}
	bfSrv := httptest.NewTLSServer(http.FileServer(http.Dir(badFontDir)))
	defer bfSrv.Close()
	bfEnv, _, _ := realEnv(t)
	bfEnv.HTTPClient = bfSrv.Client()
	bfEnv.ThemeCacheDir = t.TempDir()
	ckBadFont := Check{Format: "pdf"}
	ckBadFont.ThemeDir = bfSrv.URL
	ckBadFont.Args.Files = []string{"badfont@1.0.0"}
	ckBadFont.SetEnv(bfEnv)
	if err := ckBadFont.Execute(nil); err == nil {
		t.Fatal("expected remote theme check to fail for missing font")
	}
}
