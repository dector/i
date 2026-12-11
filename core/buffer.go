package core

import (
	"errors"
	"strings"
	"unicode/utf8"
)

var (
	// ErrInvalidUTF8 means the input text is not valid UTF-8.
	ErrInvalidUTF8 = errors.New("invalid UTF-8 text")
	// ErrInvalidRange means the range is reversed or has an invalid endpoint.
	ErrInvalidRange = errors.New("invalid buffer range")
)

// Position is a zero-based line and byte offset. The offset may be at
// the end of the line but must not split a UTF-8 code point.
type Position struct {
	Line int
	Byte int
}

// Buffer stores UTF-8 text as lines in a gap buffer. Use NewBuffer to
// construct one. A Buffer must not be copied or used concurrently.
type Buffer struct {
	lines            []string
	gapStart, gapEnd int
}

// NewBuffer constructs a Buffer from text with logical LF line breaks.
// A final LF is represented by an empty last line. An empty buffer still has
// one line. Translating file line endings is the caller's responsibility.
func NewBuffer(text string) (*Buffer, error) {
	if !utf8.ValidString(text) {
		return nil, ErrInvalidUTF8
	}
	lines := strings.Split(text, "\n")
	return &Buffer{lines: lines, gapStart: len(lines), gapEnd: len(lines)}, nil
}

// LineCount returns the number of logical lines in the buffer.
func (b *Buffer) LineCount() int {
	return len(b.lines) - (b.gapEnd - b.gapStart)
}

// fileLineCount excludes the empty storage line after a final newline.
func (b *Buffer) fileLineCount() int {
	count := b.LineCount()
	if count > 1 && b.lineText(count-1) == "" {
		return count - 1
	}
	return count
}

// ReadLines returns the lines in [start, end), without their line breaks.
// The returned slice is independent of the buffer; line text is not copied.
func (b *Buffer) ReadLines(start, end int) ([]string, error) {
	if start < 0 || end < start || end > b.LineCount() {
		return nil, ErrInvalidRange
	}
	lines := make([]string, end-start)
	for i := range lines {
		lines[i] = b.lines[b.lineIndex(start+i)]
	}
	return lines, nil
}

// Replace replaces [start, end) with text containing logical LF line breaks.
// Invalid ranges or invalid UTF-8 leave the buffer unchanged.
func (b *Buffer) Replace(start, end Position, text string) error {
	if !b.validRange(start, end) {
		return ErrInvalidRange
	}
	if !utf8.ValidString(text) {
		return ErrInvalidUTF8
	}
	if start == end && text == "" {
		return nil
	}

	prefix := b.lines[b.lineIndex(start.Line)][:start.Byte]
	suffix := b.lines[b.lineIndex(end.Line)][end.Byte:]
	if start.Line == end.Line && !strings.Contains(text, "\n") {
		b.lines[b.lineIndex(start.Line)] = prefix + text + suffix
		return nil
	}

	replacement := strings.Split(text, "\n")
	last := len(replacement) - 1
	if last == 0 {
		replacement[0] = prefix + replacement[0] + suffix
	} else {
		replacement[0] = prefix + replacement[0]
		replacement[last] += suffix
	}

	removed := end.Line - start.Line + 1
	if removed == len(replacement) {
		for i, line := range replacement {
			b.lines[b.lineIndex(start.Line+i)] = line
		}
		return nil
	}

	b.moveGap(start.Line)
	clear(b.lines[b.gapEnd : b.gapEnd+removed])
	b.gapEnd += removed
	b.growGap(len(replacement))
	copy(b.lines[b.gapStart:], replacement)
	b.gapStart += len(replacement)
	return nil
}

func (b *Buffer) lineIndex(line int) int {
	if line >= b.gapStart {
		return line + (b.gapEnd - b.gapStart)
	}
	return line
}

func (b *Buffer) validRange(start, end Position) bool {
	return (end.Line > start.Line || (end.Line == start.Line && end.Byte >= start.Byte)) &&
		b.validPosition(start) && b.validPosition(end)
}

// rangeText copies the text in a validated range for the undo history.
func (b *Buffer) rangeText(start, end Position) string {
	first := b.lines[b.lineIndex(start.Line)]
	if start.Line == end.Line {
		// Don't retain the backing string just to remember a small deletion.
		return strings.Clone(first[start.Byte:end.Byte])
	}

	var text strings.Builder
	text.WriteString(first[start.Byte:])
	for line := start.Line + 1; line < end.Line; line++ {
		text.WriteByte('\n')
		text.WriteString(b.lines[b.lineIndex(line)])
	}
	text.WriteByte('\n')
	text.WriteString(b.lines[b.lineIndex(end.Line)][:end.Byte])
	return text.String()
}

func (b *Buffer) validPosition(p Position) bool {
	if p.Line < 0 || p.Line >= b.LineCount() || p.Byte < 0 {
		return false
	}
	line := b.lines[b.lineIndex(p.Line)]
	return p.Byte == len(line) || (p.Byte < len(line) && utf8.RuneStart(line[p.Byte]))
}

func (b *Buffer) moveGap(target int) {
	gapSize := b.gapEnd - b.gapStart
	newEnd := target + gapSize
	// Clear only the slots vacated by the move, not the entire gap.
	if target < b.gapStart {
		copy(b.lines[newEnd:b.gapEnd], b.lines[target:b.gapStart])
		clear(b.lines[target:min(newEnd, b.gapStart)])
	} else if target > b.gapStart {
		copy(b.lines[b.gapStart:target], b.lines[b.gapEnd:newEnd])
		clear(b.lines[max(target, b.gapEnd):newEnd])
	}
	b.gapStart, b.gapEnd = target, newEnd
}

func (b *Buffer) growGap(needed int) {
	if b.gapEnd-b.gapStart >= needed {
		return
	}
	lines := make([]string, max(16, 2*len(b.lines), b.LineCount()+needed))
	newEnd := len(lines) - (len(b.lines) - b.gapEnd)
	copy(lines[:b.gapStart], b.lines[:b.gapStart])
	copy(lines[newEnd:], b.lines[b.gapEnd:])
	b.lines, b.gapEnd = lines, newEnd
}
