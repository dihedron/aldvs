// Package cli is what the commands of aldvs share: the environment they run
// in (the registry of renderers and the standard streams), so that tests can
// give them others.
package cli

import (
	"fmt"
	"io"
	"net/http"

	"github.com/dihedron/aldvs/pkg/render"
)

// Env is the environment of a command.
type Env struct {
	Registry      *render.Registry
	Stdin         io.Reader
	Stdout        io.Writer
	Stderr        io.Writer
	HTTPClient    *http.Client // optional override for remote theme requests (tests)
	ThemeCacheDir string       // optional override for remote theme cache directory
}

// Holder is embedded in a command to receive its environment.
type Holder struct{ env *Env }

// SetEnv is called by the command handler before Execute.
func (h *Holder) SetEnv(e *Env) { h.env = e }

// Env returns the environment; it fails if SetEnv was not called.
func (h *Holder) Env() (*Env, error) {
	if h.env == nil {
		return nil, fmt.Errorf("the command has no environment")
	}
	return h.env, nil
}

// Renderer looks a renderer up by name, with an error that lists the names.
func (e *Env) Renderer(name string) (render.Renderer, error) {
	if name == "" {
		return nil, fmt.Errorf("no output format given: use -f with one of %v", e.Registry.Names())
	}
	r, ok := e.Registry.Lookup(name)
	if !ok {
		return nil, fmt.Errorf("unknown output format %q: the formats are %v", name, e.Registry.Names())
	}
	return r, nil
}

// LangDirOption is the --lang-dir option, shared by the commands that read
// language files.
type LangDirOption struct {
	LangDir string `long:"lang-dir" description:"A directory of language files, which answer before the embedded ones."`
}

// ThemeDirOptions are the theme repository options shared by commands that load
// themes from a local directory or a remote HTTP(S) themes.json index.
type ThemeDirOptions struct {
	ThemeDir          string `long:"theme-dir" default:"." description:"The directory of theme packs (NAME-VERSION.zip) or HTTP(S) URL of a themes.json repository."`
	ThemeRefresh      bool   `long:"theme-refresh" description:"Bypass the remote theme cache and re-fetch themes.json and referenced packs."`
	ThemeOffline      bool   `long:"theme-offline" description:"Use only cached remote themes; make no network requests."`
	AllowInsecureHTTP bool   `long:"allow-insecure-http" description:"Allow cleartext http:// URLs for non-loopback remote theme repositories."`
}
