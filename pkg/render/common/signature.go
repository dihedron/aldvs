package common

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

// Signature limits from .specs/aldvs-signature.md (T-SIG-02).
const (
	MaxSignatures    = 64
	MaxSignatureText = 256
	MaxSignatureCols = 4
)

var signatureIDRx = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// SignatureSpec is a validated signature:: macro ready for rendering.
type SignatureSpec struct {
	ID          string // unique PDF /T field name
	Label       string // heading above/inside the box ("" suppresses it when explicitly set empty)
	Name        string // expected signer name
	Role        string // expected signer role / title
	DateShow    bool   // show a date line
	DateValue   string // literal date when set to a non-boolean string
	LocShow     bool   // show a location/place line
	LocValue    string // literal location when set to a non-boolean string
	Digital     bool   // true: interactive /FT /Sig PDF widget; false: ink-only visual box
	Required    bool   // AcroForm /Ff bit 2
	LockAll     bool   // /Lock << /Type /SigFieldLock /Action /All >>
	Reason      string // signing reason included in /TU
	Width       string // raw width attribute (e.g. "50%", "75mm")
	Height      string // raw height attribute (e.g. "25mm")
	Align       string // "left", "center", or "right"
	Description string // accessible /TU description
	Span        ast.Span
}

// SignatureRegistry allocates unique field IDs and enforces MaxSignatures across
// one document pass.
type SignatureRegistry struct {
	used  map[string]bool
	count int
	seq   int
}

// NewSignatureRegistry returns an empty per-document registry.
func NewSignatureRegistry() *SignatureRegistry {
	return &SignatureRegistry{used: map[string]bool{}}
}

// ParseSignature validates and registers one signature:: macro.
// defaultLabel is used when the label attribute is omitted (pass localized
// "Signature"). Explicitly writing label="" keeps Label empty.
func (r *SignatureRegistry) ParseSignature(m *ast.Macro, defaultLabel string) (SignatureSpec, string, error) {
	if r.count >= MaxSignatures {
		return SignatureSpec{}, "signature.limit", fmt.Errorf("a document may have at most %d signature areas", MaxSignatures)
	}
	id := strings.TrimSpace(m.Target)
	if id != "" {
		if !signatureIDRx.MatchString(id) {
			return SignatureSpec{}, "signature.id", fmt.Errorf("invalid signature field id %q: use 1 to 64 ASCII letters, digits, - or _", id)
		}
		if r.used[id] {
			return SignatureSpec{}, "signature.duplicate-id", fmt.Errorf("duplicate signature field id %q", id)
		}
	} else {
		for {
			r.seq++
			cand := "signature-" + strconv.Itoa(r.seq)
			if !r.used[cand] {
				id = cand
				break
			}
		}
	}
	r.used[id] = true
	r.count++

	attrs := m.Attributes
	label := defaultLabel
	if v, ok := attrs["label"]; ok {
		label = truncateRunes(strings.TrimSpace(v), MaxSignatureText)
	}
	name := truncateRunes(strings.TrimSpace(attrs["name"]), MaxSignatureText)
	role := truncateRunes(strings.TrimSpace(attrs["role"]), MaxSignatureText)
	if role == "" {
		role = truncateRunes(strings.TrimSpace(attrs["title"]), MaxSignatureText)
	}
	reason := truncateRunes(strings.TrimSpace(attrs["reason"]), MaxSignatureText)

	dateShow, dateVal := parseBoolOrText(attrs["date"])
	locShow, locVal := parseBoolOrText(attrs["location"])

	digital := true
	if v, ok := attrs["digital"]; ok {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "false", "0", "no":
			digital = false
		case "true", "1", "yes", "":
			digital = true
		}
	}

	required := slices.Contains(m.Options, "required")
	if v, ok := attrs["required"]; ok {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "1", "yes":
			required = true
		case "false", "0", "no":
			required = false
		}
	}

	lockAll := false
	if v := strings.ToLower(strings.TrimSpace(attrs["lock"])); v != "" {
		switch v {
		case "none":
		case "all":
			lockAll = true
		default:
			return SignatureSpec{}, "signature.lock", fmt.Errorf("invalid signature lock %q: use none or all", v)
		}
	}

	align := strings.ToLower(strings.TrimSpace(attrs["align"]))
	switch align {
	case "left", "center", "right":
	default:
		align = "left"
	}

	desc := buildSignatureDescription(label, name, role, reason, id)
	return SignatureSpec{
		ID:          id,
		Label:       label,
		Name:        name,
		Role:        role,
		DateShow:    dateShow,
		DateValue:   dateVal,
		LocShow:     locShow,
		LocValue:    locVal,
		Digital:     digital,
		Required:    required,
		LockAll:     lockAll,
		Reason:      reason,
		Width:       strings.TrimSpace(attrs["width"]),
		Height:      strings.TrimSpace(attrs["height"]),
		Align:       align,
		Description: desc,
		Span:        m.Span,
	}, "", nil
}

// SignatureCols parses and clamps the cols attribute of a [signatures] block.
func SignatureCols(attrs map[string]string, count int) int {
	if s := strings.TrimSpace(attrs["cols"]); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			return max(1, min(MaxSignatureCols, n))
		}
	}
	if count <= 1 {
		return 1
	}
	return 2
}

func parseBoolOrText(raw string) (bool, string) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return false, ""
	}
	switch strings.ToLower(v) {
	case "false", "0", "no":
		return false, ""
	case "true", "1", "yes":
		return true, ""
	default:
		return true, truncateRunes(v, MaxSignatureText)
	}
}

func truncateRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n >= limit {
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

func buildSignatureDescription(label, name, role, reason, id string) string {
	var parts []string
	if label != "" {
		parts = append(parts, label)
	}
	if name != "" {
		parts = append(parts, name)
	}
	if role != "" {
		parts = append(parts, role)
	}
	if reason != "" {
		parts = append(parts, reason)
	}
	if len(parts) == 0 {
		return "Signature field: " + id
	}
	return "Signature field: " + strings.Join(parts, " - ")
}
