package common

import (
	"time"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

const (
	// MaxHighlightBytes is the largest single code block that is syntax
	// highlighted; larger blocks render as plain text.
	MaxHighlightBytes = 64 << 10
	// MaxDocHighlightBytes caps total syntax-highlighted bytes per document
	// so many blocks cannot amplify regexp2 backtracking linearly.
	MaxDocHighlightBytes = 1 << 20
	// HighlightDeadline bounds wall-clock time spent tokenising one code block.
	HighlightDeadline = 2 * time.Second
)

// HighlightLimitMessage is the warning for a listing that SafeTokenise
// refused or gave up on: it is set plain.
const HighlightLimitMessage = "the code is set plain: it passes a limit of highlighting (64 KiB a listing, 1 MiB a document, 2 seconds) or its lexer is not safe"

// SafeTokenise tokenises src with Chroma for lang while guarding against:
//   - known racy/panicking stateful lexers (such as Raku/Perl6 in chroma v2.27.0),
//   - unexpected panics inside Chroma lexers, and
//   - regexp2 ReDoS amplification via per-block size, per-document byte budget,
//     and wall-clock streaming deadline.
//
// known reports whether lang matched a registered Chroma lexer.
// ok reports whether tokenisation completed cleanly within budget.
func SafeTokenise(lang, src string, docBudget *int) (tokens []chroma.Token, known bool, ok bool) {
	if len(src) > MaxHighlightBytes {
		return nil, true, false
	}
	if docBudget != nil {
		if *docBudget+len(src) > MaxDocHighlightBytes {
			return nil, true, false
		}
		*docBudget += len(src)
	}
	lexer := lexers.Get(lang)
	if lexer == nil {
		return nil, false, false
	}
	// Chroma v2.27.0's Raku/Perl6 lexer mutates shared global lexer rule slices
	// concurrently (data race) and nil-dereferences on unclosed `=begin` pods.
	if cfg := lexer.Config(); cfg != nil && cfg.Name == "Raku" {
		return nil, true, false
	}
	return tokeniseWithRecover(lexer, src, HighlightDeadline)
}

func tokeniseWithRecover(lexer chroma.Lexer, src string, limit time.Duration) (tokens []chroma.Token, known bool, ok bool) {
	known = true
	defer func() {
		if r := recover(); r != nil {
			tokens, ok = nil, false
		}
	}()
	it, err := chroma.Coalesce(lexer).Tokenise(nil, src)
	if err != nil {
		return nil, true, false
	}
	deadline := time.Now().Add(limit)
	for i := 0; ; i++ {
		if i&63 == 63 && time.Now().After(deadline) {
			return nil, true, false
		}
		tok := it()
		if tok == chroma.EOF {
			break
		}
		tokens = append(tokens, tok)
	}
	return tokens, true, true
}
