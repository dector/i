package core

import "strings"

const indentWidth = 4

// ShiftIndent shifts count lines, or the active Visual line selection, as one edit.
// A level is four spaces or one tab. The spaces option controls what gets inserted.
func (v *View) ShiftIndent(outdent, spaces bool, count int) error {
	s := v.session
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.buffers[v.active]
	if b == nil {
		return ErrUnknownBuffer
	}

	cursor := v.Cursor()
	if !b.text.validPosition(cursor) {
		return ErrInvalidRange
	}
	first := cursor.Line
	last := first + min(max(1, count)-1, b.text.LineCount()-1-first)
	if v.mode == VisualLine {
		if !b.text.validPosition(v.anchor) {
			return ErrInvalidRange
		}
		first, last = min(first, v.anchor.Line), max(first, v.anchor.Line)
	}

	unit := "\t"
	if spaces {
		unit = strings.Repeat(" ", indentWidth)
	}
	var text strings.Builder
	for line := first; line <= last; line++ {
		if line != first {
			text.WriteByte('\n')
		}
		original := b.text.lineText(line)
		if outdent {
			original = trimIndentLevel(original)
		} else if len(leadingIndent(original)) < len(original) {
			text.WriteString(unit)
		}
		text.WriteString(original)
	}
	start := Position{Line: first}
	end := Position{Line: last, Byte: len(b.text.lineText(last))}
	if _, err := b.replace(start, end, text.String(), nil); err != nil {
		return err
	}
	start.Byte = len(leadingIndent(b.text.lineText(first)))
	v.cursors[v.active] = start
	if v.mode == VisualLine {
		v.SetMode(Normal)
	}
	return nil
}

func trimIndentLevel(line string) string {
	for i := 0; i < min(indentWidth, len(line)); i++ {
		switch line[i] {
		case '\t':
			return line[i+1:]
		case ' ':
			continue
		default:
			return line[i:]
		}
	}
	return line[min(indentWidth, len(line)):]
}
