package docx

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"unicode/utf16"
)

// face is a font file the file embeds: Word asks for the four styles of a
// family apart.
type embedded struct {
	family string
	files  [4][]byte // regular, bold, italic, bold italic; nil where the family has none
}

var faceTags = [4]string{"embedRegular", "embedBold", "embedItalic", "embedBoldItalic"}

// sfntInfo reads what the embedding needs from a TrueType file: the family
// name, whether the outlines are TrueType (Word does not take CFF), and the
// embedding permission of the OS/2 table.
func sfntInfo(data []byte) (family string, truetype bool, fsType uint16, err error) {
	if len(data) < 12 {
		return "", false, 0, errors.New("not a font file")
	}
	switch binary.BigEndian.Uint32(data) {
	case 0x00010000, 0x74727565: // 1.0, "true"
		truetype = true
	case 0x4F54544F: // "OTTO": CFF outlines
	default:
		return "", false, 0, errors.New("not a TrueType or OpenType file")
	}
	n := int(binary.BigEndian.Uint16(data[4:]))
	tables := map[string][]byte{}
	for i := 0; i < n; i++ {
		rec := 12 + 16*i
		if rec+16 > len(data) {
			return "", false, 0, errors.New("the table directory is cut short")
		}
		off, size := int(binary.BigEndian.Uint32(data[rec+8:])), int(binary.BigEndian.Uint32(data[rec+12:]))
		if off < 0 || size < 0 || off+size > len(data) {
			return "", false, 0, errors.New("a table lies outside the file")
		}
		tables[string(data[rec:rec+4])] = data[off : off+size]
	}
	if os2 := tables["OS/2"]; len(os2) >= 10 {
		fsType = binary.BigEndian.Uint16(os2[8:])
	}
	family = nameOf(tables["name"])
	if family == "" {
		return "", truetype, fsType, errors.New("the font has no family name")
	}
	return family, truetype, fsType, nil
}

// nameOf is the family name of a name table: the typographic family when
// there is one, else the family.
func nameOf(t []byte) string {
	if len(t) < 6 {
		return ""
	}
	count, strOff := int(binary.BigEndian.Uint16(t[2:])), int(binary.BigEndian.Uint16(t[4:]))
	best, bestRank := "", 0
	for i := 0; i < count; i++ {
		r := 6 + 12*i
		if r+12 > len(t) {
			break
		}
		platform, id := binary.BigEndian.Uint16(t[r:]), binary.BigEndian.Uint16(t[r+6:])
		length, off := int(binary.BigEndian.Uint16(t[r+8:])), int(binary.BigEndian.Uint16(t[r+10:]))
		if (id != 1 && id != 16) || strOff+off+length > len(t) {
			continue
		}
		raw := t[strOff+off : strOff+off+length]
		var s string
		switch platform {
		case 3, 0:
			u := make([]uint16, len(raw)/2)
			for j := range u {
				u[j] = binary.BigEndian.Uint16(raw[2*j:])
			}
			s = string(utf16.Decode(u))
		case 1:
			s = string(raw)
		default:
			continue
		}
		rank := 1
		if id == 16 {
			rank = 2
		}
		if platform == 3 {
			rank += 2
		}
		if rank > bestRank && s != "" {
			best, bestRank = s, rank
		}
	}
	return best
}

// obfuscate is the scrambling Word puts on an embedded font: the first 32
// bytes are XORed with the GUID of the font, its bytes in reverse order. The
// same call unscrambles.
func obfuscate(data []byte, guid string) []byte {
	hex := strings.NewReplacer("{", "", "}", "", "-", "").Replace(guid)
	var key [16]byte
	for i := 0; i < 16; i++ {
		var b byte
		_, _ = fmt.Sscanf(hex[2*i:2*i+2], "%02x", &b)
		key[15-i] = b
	}
	out := append([]byte(nil), data...)
	for i := 0; i < 32 && i < len(out); i++ {
		out[i] ^= key[i%16]
	}
	return out
}

// guidOf is a GUID made from the family and the style, so that the same
// input gives the same file.
func guidOf(family string, style int) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("aldvs/%s/%d", family, style)))
	x := fmt.Sprintf("%X", h[:16])
	return "{" + x[0:8] + "-" + x[8:12] + "-" + x[12:16] + "-" + x[16:20] + "-" + x[20:32] + "}"
}

// readFamily reads the four files of a font of the theme.
func readFamily(fsys fs.FS, files [4]string) (embedded, []string, error) {
	var e embedded
	var warns []string
	for i, f := range files {
		if f == "" {
			continue
		}
		data, err := fs.ReadFile(fsys, "fonts/"+f)
		if err != nil {
			return e, nil, fmt.Errorf("the font file %s: %w", f, err)
		}
		family, ok, fsType, err := sfntInfo(data)
		if err != nil {
			return e, nil, fmt.Errorf("the font file %s: %w", f, err)
		}
		if i == 0 {
			e.family = family
		}
		switch {
		case !ok:
			warns = append(warns, fmt.Sprintf("the font %s has CFF outlines, which Word cannot embed: it is not embedded", f))
		case fsType&0x2 != 0:
			warns = append(warns, fmt.Sprintf("the font %s does not allow embedding (its OS/2 fsType is %d): it is not embedded", f, fsType))
		default:
			e.files[i] = data
		}
	}
	return e, warns, nil
}
