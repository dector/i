package core

import (
	"errors"
	"strings"
	"unicode/utf8"
)

var (
	ErrNoSearch      = errors.New("no previous search")
	ErrNotFound      = errors.New("pattern not found")
	ErrInvalidSearch = errors.New("expected a single-line UTF-8 search pattern")
)

// Search finds a literal match in the active buffer, wrapping once at its end.
// An empty pattern reuses the most recent one.
func (v *View) Search(pattern string, backward bool, count int) error {
	if !utf8.ValidString(pattern) || strings.ContainsRune(pattern, '\n') {
		return ErrInvalidSearch
	}
	if pattern == "" {
		pattern = v.searchPattern
	}
	if pattern == "" {
		return ErrNoSearch
	}
	v.searchPattern, v.searchBackward = pattern, backward
	return v.find(pattern, backward, count)
}

// RepeatSearch searches in the original direction or its opposite.
func (v *View) RepeatSearch(opposite bool, count int) error {
	if v.searchPattern == "" {
		return ErrNoSearch
	}
	return v.find(v.searchPattern, v.searchBackward != opposite, count)
}

func (v *View) find(pattern string, backward bool, count int) error {
	s := v.session
	s.mu.RLock()
	defer s.mu.RUnlock()
	b := s.buffers[v.active]
	if b == nil {
		return ErrUnknownBuffer
	}
	from := v.Cursor()
	if !b.text.validPosition(from) {
		return ErrInvalidRange
	}
	first, ok := b.text.findLiteral(from, pattern, backward)
	if !ok {
		return ErrNotFound
	}
	target := first
	for done := 1; done < count; done++ {
		target, _ = b.text.findLiteral(target, pattern, backward)
		if target == first {
			// Once all matches have been visited, avoid scanning the same cycle again.
			count = done + 1 + (count-done-1)%done
		}
	}
	v.cursors[v.active] = target
	return nil
}

func (b *Buffer) findLiteral(from Position, pattern string, backward bool) (Position, bool) {
	step := 1
	if backward {
		step = -1
	}
	line, total := from.Line, b.LineCount()
	for visited := 0; visited <= total; visited++ {
		text := b.lineText(line)
		if backward {
			end := len(text)
			if visited == 0 {
				// Include enough bytes for a match starting before the cursor.
				end = from.Byte + min(end-from.Byte, len(pattern)-1)
			}
			if at := strings.LastIndex(text[:end], pattern); at >= 0 {
				return Position{Line: line, Byte: at}, true
			}
		} else {
			start := 0
			if visited == 0 {
				start = b.afterRune(from).Byte
			}
			if at := strings.Index(text[start:], pattern); at >= 0 {
				return Position{Line: line, Byte: start + at}, true
			}
		}
		line = (line + step + total) % total
	}
	return from, false
}
