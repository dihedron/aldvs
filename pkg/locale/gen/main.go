// Command gen makes the language files embedded in aldvs from the locale
// files of Asciidoctor (data/locale/attributes-*.adoc, MIT licence):
//
//	go run ./pkg/locale/gen -src ../asciidoctor/data/locale -out pkg/locale/builtin
//
// Languages that the embedded fonts cannot draw are left out (-skip). The
// differences that aldvs makes on purpose are in overrides.yaml.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/dihedron/aldvs/pkg/locale"
)

// defaultSkip are the files of Asciidoctor for scripts that Noto Serif, Sans
// and Sans Mono have no glyphs for.
const defaultSkip = "ar,fa,ja,ko,th,zh_CN,zh_TW"

func main() {
	src := flag.String("src", "", "the directory data/locale of Asciidoctor")
	out := flag.String("out", "pkg/locale/builtin", "where the language files are written")
	skip := flag.String("skip", defaultSkip, "the tags (as Asciidoctor writes them) to leave out")
	add := flag.String("added", "pkg/locale/gen/added.yaml", "the labels aldvs adds to those of Asciidoctor")
	over := flag.String("overrides", "pkg/locale/gen/overrides.yaml", "the differences aldvs makes on purpose")
	flag.Parse()
	if *src == "" {
		fmt.Fprintln(os.Stderr, "gen: -src is required")
		os.Exit(2)
	}
	o, err := readOverrides(*over)
	if err == nil {
		added, err = readAdded(*add)
	}
	if err == nil {
		err = generate(*src, *out, strings.Split(*skip, ","), o)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

// override is a label that aldvs sets differently from Asciidoctor. It
// names the Asciidoctor value too, so that a change upstream is noticed.
type override struct {
	Asciidoctor string `yaml:"asciidoctor"`
	Aldvs       string `yaml:"aldvs"`
	Why         string `yaml:"why"`
}

// added maps a tag, then a key, to a label that aldvs adds and Asciidoctor
// does not have.
var added map[string]map[string]string

func readAdded(file string) (map[string]map[string]string, error) {
	b, err := os.ReadFile(filepath.Clean(file))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var a map[string]map[string]string
	if err := yaml.Unmarshal(b, &a); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return a, nil
}

// overrides maps a tag, then a key, to the override.
type overrides map[string]map[string]override

func readOverrides(file string) (overrides, error) {
	b, err := os.ReadFile(filepath.Clean(file))
	if os.IsNotExist(err) {
		return overrides{}, nil
	}
	if err != nil {
		return nil, err
	}
	var o overrides
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&o); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	for tag, keys := range o {
		for k, v := range keys {
			if v.Asciidoctor == "" || v.Aldvs == "" {
				return nil, fmt.Errorf("%s: %s %s: give both asciidoctor and aldvs", file, tag, k)
			}
		}
	}
	return o, nil
}

var (
	attrRx  = regexp.MustCompile(`^:([a-z-]+): +(.+)$`)
	ifdefRx = regexp.MustCompile(`^ifdef::[a-z-]+\[:([a-z-]+): +(.+)\]$`)
	creditR = regexp.MustCompile(`courtesy of ([^<,(]+?)(?: *<[^>]*>)?(?:,| with | and |$)`)
)

// parseAdoc reads a locale file of Asciidoctor: the labels of the table of
// keys, by key, and the name of the translator.
func parseAdoc(data []byte) (map[string]string, string) {
	labels, credit := map[string]string{}, ""
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "//") {
			if m := creditR.FindStringSubmatch(line); m != nil && credit == "" {
				credit = strings.TrimSpace(m[1])
			}
			continue
		}
		m := attrRx.FindStringSubmatch(line)
		if m == nil {
			m = ifdefRx.FindStringSubmatch(line)
		}
		if m == nil {
			continue
		}
		if key, ok := locale.KeyOf(m[1]); ok {
			labels[key] = strings.TrimSpace(m[2])
		}
	}
	return labels, credit
}

func generate(src, out string, skip []string, over overrides) error {
	files, err := filepath.Glob(filepath.Join(src, "attributes-*.adoc"))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no attributes-*.adoc in %s", src)
	}
	if err := os.MkdirAll(out, 0o750); err != nil {
		return err
	}
	done := map[string]bool{}
	for _, f := range files {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "attributes-"), ".adoc")
		if contains(skip, name) {
			continue
		}
		tag, err := locale.NormalizeTag(name)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		b, err := os.ReadFile(filepath.Clean(f))
		if err != nil {
			return err
		}
		labels, credit := parseAdoc(b)
		for key, o := range over[tag] {
			if labels[key] != o.Asciidoctor {
				return fmt.Errorf("%s: the override of %s says Asciidoctor has %q, the file has %q: look at it again", tag, key, o.Asciidoctor, labels[key])
			}
			labels[key] = o.Aldvs
		}
		for key, v := range added[tag] {
			if _, ok := labels[key]; ok {
				return fmt.Errorf("%s: Asciidoctor has %s now: take it out of added.yaml", tag, key)
			}
			labels[key] = v
		}
		done[tag] = true
		if err := os.WriteFile(filepath.Join(out, tag+".yaml"), render(tag, filepath.Base(f), credit, labels, over[tag], added[tag]), 0o600); err != nil {
			return err
		}
	}
	for tag := range over {
		if !done[tag] {
			return fmt.Errorf("overrides.yaml has %s, which is not generated", tag)
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, l := range list {
		if strings.TrimSpace(l) == s {
			return true
		}
	}
	return false
}

func render(tag, file, credit string, labels map[string]string, over map[string]override, add map[string]string) []byte {
	var b bytes.Buffer
	b.WriteString("# Made by pkg/locale/gen from the locale files of Asciidoctor (MIT licence).\n# Do not edit: change overrides.yaml, or send the change to Asciidoctor.\n")
	fmt.Fprintf(&b, "lang: %s\n", tag)
	src := "Asciidoctor, data/locale/" + file
	if credit != "" {
		src += ", courtesy of " + credit
	}
	if len(over) > 0 {
		keys := make([]string, 0, len(over))
		for k := range over {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		src += "; changed by aldvs: " + strings.Join(keys, ", ")
	}
	if len(add) > 0 {
		keys := make([]string, 0, len(add))
		for k := range add {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		src += "; added by aldvs"
		if tag != "en" {
			src += " (machine translation, not reviewed)"
		}
		src += ": " + strings.Join(keys, ", ")
	}
	fmt.Fprintf(&b, "source: %s\n", quote(src))
	last := ""
	for _, k := range locale.Keys() {
		v, ok := labels[k.Key]
		if !ok {
			continue
		}
		group, name, _ := strings.Cut(k.Key, ".")
		if group != last {
			fmt.Fprintf(&b, "%s:\n", group)
			last = group
		}
		fmt.Fprintf(&b, "  %s: %s\n", name, quote(v))
	}
	return b.Bytes()
}

// quote writes a string as a YAML scalar.
func quote(s string) string {
	out, err := yaml.Marshal(s)
	if err != nil {
		return fmt.Sprintf("%q", s)
	}
	return strings.TrimSpace(string(out))
}
