// Public domain (CC0). Originally github.com/speedata/hyphenation by Patrick
// Gundlach; changed in aldvs to match single-letter patterns.

// Package hyphenation hyphenates words with TeXs algorithm.
//
// The algorithm is used in TeX and originally from Franklin Liang, his thesis can be downloaded from
// https://www.tug.org/docs/liang%20/liang-thesis.pdf
//
// You need pattern files which can be downloaded from
// http://ctan.math.utah.edu/ctan/tex-archive/language/hyph-utf8/tex/generic/hyph-utf8/patterns/txt/
package hyphenation

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"sync"
	"unicode"
)

const (
	// maxPatternBytes caps pattern input read by New to prevent unbounded
	// memory growth on malformed or adversarial inputs.
	maxPatternBytes = 16 << 20 // 16 MiB
	// maxPatternCount caps the number of distinct patterns loaded by New.
	maxPatternCount = 200_000
	// maxCachedWords caps entries in Lang.hyphenatedWords so unique-word
	// streams cannot grow the cache without bound.
	maxCachedWords = 16_384
	// maxCachedWordRunes skips caching unusually long words.
	maxCachedWordRunes = 128
)

func isASCIIDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

// Lang is a language object for hyphenation.
// Use it by calling New(), otherwise the object is not initialized properly.
// A Lang is safe for concurrent use by multiple goroutines.
type Lang struct {
	// mu guards hyphenatedWords, the cache of doHyphenate.
	mu              sync.Mutex
	hyphenatedWords map[string][]patternposition
	patterns        map[string][]byte
	maxPatternLen   int
	Leftmin         int // The minimum number of non hyphenated runes at the beginning of a word. Defaults to 0.
	Rightmin        int // The minimum number of non hyphenated runes at the end of a word. Defaults to 0.
}

// New loads patterns from the reader. Patterns are word substrings with a hyphenation priority
// between each letter, 0s omitted. Example patterns are “.ach4 at3est 4if.” where a dot
// denotes a word boundary. An odd number means “don't hyphenate here”, everything else allows
// hyphenation at this point. The final priority for each position is the maximum of each priority
// given in each applied pattern.
func New(r io.Reader) (*Lang, error) {
	l := &Lang{Leftmin: 0, Rightmin: 0}
	l.patterns = make(map[string][]byte)
	l.hyphenatedWords = make(map[string][]patternposition)
	lr := &io.LimitedReader{R: r, N: maxPatternBytes + 1}
	s := bufio.NewScanner(lr)
	s.Split(bufio.ScanWords)

	var wordpart []rune

	// for each word in the pattern file
	for s.Scan() {
		if lr.N == 0 {
			return nil, fmt.Errorf("hyphenation: pattern input exceeds %d bytes", maxPatternBytes)
		}
		pattern := s.Text()
		runes := []rune(pattern)
		wordpart = wordpart[:0]
		pat := make([]byte, 0, len(runes)+1)
		var prev rune

		for idx, v := range runes {
			if isASCIIDigit(v) {
				if idx > 0 && isASCIIDigit(prev) {
					return nil, fmt.Errorf("hyphenation: consecutive digits in pattern %q", pattern)
				}
				prev = v
				continue
			}
			var prio byte
			if isASCIIDigit(prev) {
				prio = byte(prev) - '0'
			}
			if v == '.' {
				switch {
				case idx == 0:
					// Leading word-boundary dot.
					wordpart = append(wordpart, v)
				case idx == len(runes)-1 && len(wordpart) > 0 && wordpart[len(wordpart)-1] != '.':
					// Trailing word-boundary dot: preserve any digit immediately before it.
					wordpart = append(wordpart, v)
					pat = append(pat, prio)
				default:
					return nil, fmt.Errorf("hyphenation: malformed dot in pattern %q", pattern)
				}
				prev = v
				continue
			}
			wordpart = append(wordpart, v)
			pat = append(pat, prio)
			prev = v
		}
		if len(wordpart) == 0 || (len(wordpart) == 1 && wordpart[0] == '.') {
			return nil, fmt.Errorf("hyphenation: pattern %q contains no letters", pattern)
		}
		if wordpart[len(wordpart)-1] != '.' {
			if isASCIIDigit(prev) {
				pat = append(pat, byte(prev)-'0')
			} else {
				pat = append(pat, 0)
			}
		}

		key := string(wordpart)
		if _, exists := l.patterns[key]; !exists && len(l.patterns) >= maxPatternCount {
			return nil, fmt.Errorf("hyphenation: pattern count exceeds %d", maxPatternCount)
		}
		l.patterns[key] = pat
		if len(wordpart) > l.maxPatternLen {
			l.maxPatternLen = len(wordpart)
		}
		// pattern   | wordpart | pat
		// uto1      | uto      | 0,0,0,1
		// .un3g     | .ung     | 0,0,3,0
		// h2en.     | hen.     | 0,2,0,0
		// 4c4ht4.   | cht.     | 4,4,0,4
		// .na5d4p4. | .nadp.   | 0,0,5,4,4
	}
	if err := s.Err(); err != nil {
		return nil, err
	}
	if lr.N == 0 {
		return nil, fmt.Errorf("hyphenation: pattern input exceeds %d bytes", maxPatternBytes)
	}
	return l, nil
}

// Clone returns a Lang that shares the patterns with l, which hyphenating
// never changes, and has l's minimums and a word cache of its own. Parsing
// patterns is expensive and the cache grows with every new word, so users of
// one pattern set that come and go, such as documents, each take a clone: the
// patterns are parsed once, and a clone's cache goes away with it.
func (l *Lang) Clone() *Lang {
	return &Lang{
		hyphenatedWords: make(map[string][]patternposition),
		patterns:        l.patterns,
		maxPatternLen:   l.maxPatternLen,
		Leftmin:         l.Leftmin,
		Rightmin:        l.Rightmin,
	}
}

type patternposition struct {
	startpos int
	wordpart []rune
	pattern  []byte
}

func (l *Lang) doHyphenate(rword []rune) []patternposition {
	str := string(rword)
	l.mu.Lock()
	pp, ok := l.hyphenatedWords[str]
	l.mu.Unlock()
	if ok {
		return pp
	}
	var patterninfo []patternposition
	var startpos int
	var wordpart []rune
	maxlen := len(rword)
	if len(l.patterns) == 0 {
		return nil
	}
	// generate substrings up to the longest loaded pattern length
	for j := 1; j < maxlen; j++ {
		startpos = j - 1
		end := maxlen
		if l.maxPatternLen > 0 && startpos+l.maxPatternLen < end {
			end = startpos + l.maxPatternLen
		}
		for i := j; i <= end; i++ {
			wordpart = rword[startpos:i]

			// if there is a pattern for this substring
			if pattern, ok := l.patterns[string(wordpart)]; ok {
				patterninfo = append(patterninfo, patternposition{
					startpos: startpos,
					wordpart: wordpart,
					pattern:  pattern,
				})
			}
		}
	}
	if len(rword) <= maxCachedWordRunes {
		l.mu.Lock()
		if len(l.hyphenatedWords) >= maxCachedWords {
			clear(l.hyphenatedWords)
		}
		l.hyphenatedWords[str] = patterninfo
		l.mu.Unlock()
	}
	return patterninfo
}

// DebugHyphenate returns a multi-line string with information about the patterns used and the priorities.
func (l *Lang) DebugHyphenate(word string) string {
	var rword []rune
	for _, letter := range "." + word + "." {
		rword = append(rword, unicode.ToLower(letter))
	}
	breakpoints := l.doHyphenate(rword)
	maxPrio := make([]byte, len(rword)-1)
	var b strings.Builder
	b.WriteString("   ")
	for _, v := range rword {
		b.WriteRune(v)
		b.WriteString("   ")
	}
	b.WriteByte(10)

	for _, bp := range breakpoints {
		startpos := bp.startpos
		sub := 1

		if bp.wordpart[0] == '.' {
			sub = 0
		}
		for i := 0; i < len(bp.pattern); i++ {
			if idx := startpos - sub + i; idx >= 0 && idx < len(maxPrio) && bp.pattern[i] > maxPrio[idx] {
				maxPrio[idx] = bp.pattern[i]
			}
		}

		b.WriteString("    ")
		for i := 0; i < bp.startpos-sub; i++ {
			b.WriteString(" |  ")
		}
		for i := 0; i < len(bp.pattern); i++ {
			b.WriteRune(' ')
			b.WriteRune('0' + rune(bp.pattern[i]))
			b.WriteRune(' ')
			b.WriteRune(' ')
		}
		for i := bp.startpos + len(bp.pattern) - sub; i < len(rword)-1; i++ {
			b.WriteString(" |  ")
		}
		b.WriteString("  ")
		var pat []byte
		if bp.wordpart[0] == '.' {
			pat = append(pat, 0)
			pat = append(pat, bp.pattern...)
		} else {
			pat = bp.pattern
		}

		for i := 0; i < len(bp.wordpart); i++ {
			if i < len(pat) && pat[i] > 0 {
				// the priority
				b.WriteRune(rune(pat[i]) + '0')
			}
			// the word part
			b.WriteRune(bp.wordpart[i])
		}
		if len(bp.pattern) > 0 && len(bp.wordpart) > 0 && bp.wordpart[len(bp.wordpart)-1] != '.' {
			lastprio := bp.pattern[len(bp.pattern)-1]
			if lastprio > 0 {
				b.WriteRune(rune(lastprio) + '0')
			}
		}
		b.WriteByte(10)
	}
	b.WriteString("max: ")
	for i := 0; i < len(maxPrio); i++ {
		b.WriteRune('0' + rune(maxPrio[i]))
		b.WriteString("   ")
	}
	b.WriteByte(10)

	b.WriteString("final: ")
	for i := 1; i < len(rword)-1; i++ {
		b.WriteRune(rword[i])
		b.WriteRune(' ')
		if maxPrio[i]%2 == 0 {
			b.WriteRune(' ')
		} else {
			b.WriteRune('-')
		}
		b.WriteRune(' ')

	}

	b.WriteByte(10)
	return b.String()
}

// Hyphenate returns an array of int with resulting break points.
// For example the word “developers” with English (US) hyphenation
// patterns could return [2 5 7 9] which means de-vel-op-er-s
func (l *Lang) Hyphenate(word string) []int {
	var rword []rune
	for _, letter := range "." + word + "." {
		rword = append(rword, unicode.ToLower(letter))
	}

	breakpoints := l.doHyphenate(rword)
	maxPrio := make([]byte, len(rword)-1)

	for _, bp := range breakpoints {
		// pattern is a byte slice such as [0 0 1 0]
		// associated with the word part, "dev" for example
		// the pattern in the hyphenation file would be
		// de1v or similar 0d0e1v0
		// when the pattern contains a dot at the beginning, this
		// marks the start of the word. Therefore there is no
		// priority before the .
		startpos := bp.startpos
		if bp.wordpart[0] == '.' {
			startpos++
		}
		for i := 0; i < len(bp.pattern); i++ {
			if idx := startpos - 1 + i; idx >= 0 && idx < len(maxPrio) && bp.pattern[i] > maxPrio[idx] {
				maxPrio[idx] = bp.pattern[i]
			}
		}
	}
	// the odd entries in maxPrio are valid break points
	var positions []int
	left := max(l.Leftmin, 1)
	right := len(maxPrio) - max(l.Rightmin, 1)
	for i := left; i < right; i++ {
		if maxPrio[i]%2 != 0 {
			positions = append(positions, i)
		}
	}
	return positions
}
