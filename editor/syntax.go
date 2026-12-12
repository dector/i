package editor

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/gdamore/tcell/v2"

	"i/core"
)

type syntaxSpan struct {
	start, end int // Byte offsets within one buffer line.
	color      tcell.Color
}

type syntaxCache struct {
	id       core.BufferID
	path     string
	revision core.Revision
	lexer    chroma.Lexer
	lines    [][]syntaxSpan
}

func (e *Editor) syntaxLines(id core.BufferID, path string, lineCount int, revision core.Revision) [][]syntaxSpan {
	if e.syntaxOff || path == "" {
		return nil
	}
	cache := &e.syntax
	if cache.id != id || cache.path != path {
		*cache = syntaxCache{id: id, path: path, lexer: lexers.Match(path)}
	}
	if cache.lexer == nil || cache.lexer.Config().Name == "plaintext" {
		return nil
	}
	if cache.revision != revision {
		lines, rev, err := e.session.ReadLines(id, 0, lineCount)
		if err != nil || rev != revision {
			return nil
		}
		cache.lines = tokenizeSyntax(cache.lexer, lines)
		cache.revision = revision
	}
	return cache.lines
}

func tokenizeSyntax(lexer chroma.Lexer, lines []string) [][]syntaxSpan {
	// Lex the entire buffer, so multiline tokens work even when their opening
	// delimiter is off screen. Supply the trailing newline some lexers need.
	text := strings.Join(lines, "\n")
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	iter, err := lexer.Tokenise(&chroma.TokeniseOptions{State: "root"}, text)
	if err != nil {
		return nil
	}
	spans := make([][]syntaxSpan, len(lines))
	line, offset := 0, 0
	for token := iter(); token != chroma.EOF; token = iter() {
		remaining, ok := strings.CutPrefix(text, token.Value)
		if !ok {
			return nil // A lexer that rewrites text cannot provide reliable offsets.
		}
		text = remaining
		color := syntaxColor(token.Type)
		for value := token.Value; value != ""; {
			part, rest, newline := strings.Cut(value, "\n")
			end := offset + len(part)
			if color != tcell.ColorDefault && offset < end {
				spans[line] = append(spans[line], syntaxSpan{offset, end, color})
			}
			offset = end
			if newline {
				line++
				offset = 0
			}
			value = rest
		}
	}
	if text != "" {
		return nil
	}
	return spans
}

func syntaxColor(token chroma.TokenType) tcell.Color {
	switch {
	case token.InCategory(chroma.Comment):
		return tcell.NewHexColor(0xa0958e)
	case token.InCategory(chroma.Keyword):
		return tcell.NewHexColor(0xf6a37a)
	case token.InSubCategory(chroma.LiteralString):
		return tcell.NewHexColor(0xa9c690)
	case token.InCategory(chroma.Literal), token == chroma.NameConstant:
		return tcell.NewHexColor(0xd8b4e2)
	case token.InSubCategory(chroma.NameFunction), token == chroma.NameClass,
		token == chroma.NameTag, token == chroma.GenericHeading, token == chroma.GenericSubheading:
		return tcell.NewHexColor(0x9dc4df)
	case token == chroma.NameAttribute, token.InSubCategory(chroma.NameBuiltin):
		return tcell.NewHexColor(0xe4c180)
	default:
		return tcell.ColorDefault
	}
}
