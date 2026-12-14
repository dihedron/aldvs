package cli

import (
	"context"
	"fmt"

	"github.com/dihedron/aldvs/internal/remotetheme"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/theme"
	defaulttheme "github.com/dihedron/aldvs/pkg/theme/builtin/default"
)

// ThemePacks returns the packs of a resolved theme as plain data for a
// request, from the root parent to the theme. The built-in default theme is
// left out: every renderer has it.
func ThemePacks(res *theme.Resolved) ([]render.ThemePack, error) {
	builtin := defaulttheme.Pack()
	var out []render.ThemePack
	for _, p := range res.Chain {
		if p == builtin {
			continue
		}
		files, err := p.Files()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p.Path, err)
		}
		out = append(out, render.ThemePack{Path: p.Path, Files: files})
	}
	return out, nil
}

// RemoteOptions constructs remotetheme.Options wired to env and opts.
func RemoteOptions(env *Env, opts ThemeDirOptions, onPack func(key string, cached bool)) remotetheme.Options {
	return remotetheme.Options{
		AllowInsecureHTTP: opts.AllowInsecureHTTP,
		Refresh:           opts.ThemeRefresh,
		Offline:           opts.ThemeOffline,
		CacheDir:          env.ThemeCacheDir,
		HTTPClient:        env.HTTPClient,
		OnWarn: func(msg string) {
			_, _ = fmt.Fprintf(env.Stderr, "aldvs: warning: %s\n", msg)
		},
		OnPack: onPack,
	}
}

// ResolveTheme resolves ref from either a local directory or a remote HTTP(S)
// themes.json repository, depending on opts.ThemeDir.
func ResolveTheme(ctx context.Context, env *Env, opts ThemeDirOptions, ref theme.Ref, onPack func(key string, cached bool)) (*theme.Resolved, error) {
	dir := opts.ThemeDir
	if dir == "" {
		dir = "."
	}
	if remotetheme.IsRemote(dir) {
		return remotetheme.Resolve(ctx, dir, ref, defaulttheme.Pack(), RemoteOptions(env, opts, onPack))
	}
	cat, errs := theme.ScanDir(dir, defaulttheme.Pack())
	for _, e := range errs {
		_, _ = fmt.Fprintf(env.Stderr, "aldvs: warning: %v\n", e)
	}
	return cat.Resolve(ref)
}
