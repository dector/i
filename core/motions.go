package core

import (
	"errors"
	"unicode"
	"unicode/utf8"
)

// ErrInvalidMotion means the requested motion is unknown.
var ErrInvalidMotion = errors.New("invalid word motion")

// Motion selects a cursor movement or a linewise operator target.
type Motion uint8

// WordMotion denotes the four word-boundary motions.
type WordMotion = Motion

const (
	WordStart    Motion = iota // w
	WordEnd                    // e
	BigWordStart               // W
	BigWordEnd                 // E
	ToLeft
	ToRight
	ToDown
	ToUp
	ToLineStart
	ToLineEnd
	WholeLine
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

func (b *Buffer) lineText(line int) string {
	return b.lines[b.lineIndex(line)]
}

func (b *Buffer) lastRune(line int) Position {
	text := b.lineText(line)
	_, size := utf8.DecodeLastRuneInString(text)
	return Position{Line: line, Byte: len(text) - size}
}

func (b *Buffer) offsetRune(p Position, count int) Position {
	text := b.lineText(p.Line)
	for count > 0 && p.Byte < len(text) {
		_, size := utf8.DecodeRuneInString(text[p.Byte:])
		p.Byte += size
		count--
	}
	for count < 0 && p.Byte > 0 {
		_, size := utf8.DecodeLastRuneInString(text[:p.Byte])
		p.Byte -= size
		count++
	}
	return p
}

func (b *Buffer) motionTarget(from Position, motion Motion, count int) (Position, error) {
	if !b.validPosition(from) {
		return Position{}, ErrInvalidRange
	}
	count = max(1, count)
	switch motion {
	case WordStart, WordEnd, BigWordStart, BigWordEnd:
		p := from
		for range count {
			next, _ := b.WordTarget(p, motion)
			if next == p {
				break
			}
			p = next
		}
		return p, nil
	case ToLeft:
		return b.offsetRune(from, -count), nil
	case ToRight:
		return b.offsetRune(from, count), nil
	case ToLineStart:
		return Position{Line: from.Line}, nil
	case ToLineEnd:
		return b.lastRune(from.Line + min(count-1, b.LineCount()-1-from.Line)), nil
	case ToDown, ToUp:
		line := from.Line
		if motion == ToDown {
			line += min(count, b.LineCount()-1-line)
		} else {
			line -= min(count, line)
		}
		text := b.lineText(line)
		col := min(from.Byte, len(text))
		for col < len(text) && !utf8.RuneStart(text[col]) {
			col--
		}
		return Position{Line: line, Byte: col}, nil
	default:
		return Position{}, ErrInvalidMotion
	}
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
