package core

import (
	"errors"
	"unicode"
	"unicode/utf8"
)

// ErrInvalidMotion means the requested word motion is unknown.
var ErrInvalidMotion = errors.New("invalid word motion")

// WordMotion chooses a word boundary. Big-word motions treat every run of
// non-whitespace as one word, regardless of punctuation.
type WordMotion uint8

const (
	WordStart    WordMotion = iota // w
	WordEnd                        // e
	BigWordStart                   // W
	BigWordEnd                     // E
)

// WordTarget returns the motion's destination without changing the buffer.
// End motions return the start of the last code point, not the byte after it.
func (b *Buffer) WordTarget(from Position, motion WordMotion) (Position, error) {
	if !b.validPosition(from) {
		return Position{}, ErrInvalidRange
	}
	switch motion {
	case WordStart, BigWordStart:
		target, _ := b.nextWordStart(from, motion == BigWordStart)
		return target, nil
	case WordEnd, BigWordEnd:
		return b.nextWordEnd(from, motion == BigWordEnd), nil
	default:
		return Position{}, ErrInvalidMotion
	}
}

// WordTarget computes a word motion against a single buffer revision.
func (s *Session) WordTarget(id BufferID, from Position, motion WordMotion) (Position, Revision, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b := s.buffers[id]
	if b == nil {
		return Position{}, 0, ErrUnknownBuffer
	}
	target, err := b.text.WordTarget(from, motion)
	if err != nil {
		return Position{}, 0, err
	}
	return target, b.revision, nil
}

// The boolean distinguishes a word boundary from running out of text.
func (b *Buffer) nextWordStart(from Position, big bool) (Position, bool) {
	first := b.wordClassAt(from, big)
	skipCurrent := first != wordSpace && first != wordEmptyLine
	p := from
	for {
		next, ok := b.nextWordPosition(p)
		if !ok {
			return p, false
		}
		class := b.wordClassAt(next, big)
		if class == wordSpace {
			skipCurrent = false
		} else if !skipCurrent || next.Line != from.Line || class != first {
			return next, true
		}
		p = next
	}
}

func (b *Buffer) nextWordEnd(from Position, big bool) Position {
	p, ok := b.nextWordPosition(from)
	if !ok {
		return from
	}
	return b.wordEndAtOrAfter(p, big)
}

func (b *Buffer) wordEndAtOrAfter(p Position, big bool) Position {
	class := b.wordClassAt(p, big)
	for {
		next, ok := b.nextWordPosition(p)
		if !ok {
			return p
		}
		nextClass := b.wordClassAt(next, big)
		if class != wordSpace && class != wordEmptyLine && (next.Line != p.Line || nextClass != class) {
			return p
		}
		p, class = next, nextClass
	}
}

// Iterate rune starts, treating an empty line as a single position. A line
// break separates words but is not itself a destination on a nonempty line.
func (b *Buffer) nextWordPosition(p Position) (Position, bool) {
	line := b.lines[b.lineIndex(p.Line)]
	if p.Byte < len(line) {
		_, size := utf8.DecodeRuneInString(line[p.Byte:])
		if p.Byte+size < len(line) {
			return Position{Line: p.Line, Byte: p.Byte + size}, true
		}
	}
	if p.Line+1 < b.LineCount() {
		return Position{Line: p.Line + 1}, true
	}
	return p, false
}

type wordClass uint8

const (
	wordSpace wordClass = iota
	wordEmptyLine
	wordIdentifier
	wordPunctuation
)

func (b *Buffer) wordClassAt(p Position, big bool) wordClass {
	line := b.lines[b.lineIndex(p.Line)]
	if len(line) == 0 {
		return wordEmptyLine
	}
	if p.Byte == len(line) {
		return wordSpace
	}
	r, _ := utf8.DecodeRuneInString(line[p.Byte:])
	if unicode.IsSpace(r) {
		return wordSpace
	}
	if big || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) {
		return wordIdentifier
	}
	return wordPunctuation
}
