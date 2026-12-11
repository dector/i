package core

import "unicode/utf8"

// DeleteWord deletes the range selected by a word motion as one edit.
func (v *View) DeleteWord(motion WordMotion) error {
	return v.delete(motion, false)
}

// DeleteLine deletes the active line as one edit.
func (v *View) DeleteLine() error {
	return v.delete(WordStart, true)
}

func (v *View) delete(motion WordMotion, wholeLine bool) error {
	r, err := v.deleteRange(motion, wholeLine)
	if err != nil {
		return err
	}
	if _, err := v.session.Replace(v.active, r.revision, r.start, r.end, ""); err != nil {
		return err
	}
	v.cursors[v.active] = r.cursor
	return nil
}

type operatorRange struct {
	start, end Position
	cursor     Position
	revision   Revision
}

func (v *View) deleteRange(motion WordMotion, wholeLine bool) (operatorRange, error) {
	s := v.session
	s.mu.RLock()
	defer s.mu.RUnlock()
	b := s.buffers[v.active]
	if b == nil {
		return operatorRange{}, ErrUnknownBuffer
	}
	from := v.Cursor()
	if !b.text.validPosition(from) {
		return operatorRange{}, ErrInvalidRange
	}
	if wholeLine {
		r := b.text.lineDeleteRange(from.Line)
		r.revision = b.revision
		return r, nil
	}
	end, err := b.text.wordOperatorEnd(from, motion)
	if err != nil {
		return operatorRange{}, err
	}
	return operatorRange{start: from, end: end, cursor: from, revision: b.revision}, nil
}

func (b *Buffer) lineDeleteRange(line int) operatorRange {
	r := operatorRange{start: Position{Line: line}, cursor: Position{Line: line}}
	if line+1 < b.LineCount() {
		r.end = Position{Line: line + 1}
		// The last empty slot can be the file's final newline, not a line of code.
		if line > 0 && line+2 == b.LineCount() && b.lines[b.lineIndex(line+1)] == "" {
			r.cursor.Line--
		}
		return r
	}

	r.end = Position{Line: line, Byte: len(b.lines[b.lineIndex(line)])}
	if line > 0 {
		// With no following line break, consume the preceding one instead.
		r.start = Position{Line: line - 1, Byte: len(b.lines[b.lineIndex(line-1)])}
		r.cursor.Line--
	}
	return r
}

func (b *Buffer) wordOperatorEnd(from Position, motion WordMotion) (Position, error) {
	switch motion {
	case WordStart, BigWordStart:
		target, found := b.nextWordStart(from, motion == BigWordStart)
		if !found || target.Line != from.Line {
			// dw at the end of a line deletes through the line's text, not its newline.
			return Position{Line: from.Line, Byte: len(b.lines[b.lineIndex(from.Line)])}, nil
		}
		return target, nil
	case WordEnd, BigWordEnd:
		target := b.nextWordEnd(from, motion == BigWordEnd)
		line := b.lines[b.lineIndex(target.Line)]
		if target.Byte < len(line) {
			_, size := utf8.DecodeRuneInString(line[target.Byte:])
			target.Byte += size
		} else if target.Line > from.Line && target.Line+1 == b.LineCount() && line == "" {
			// Don't include the final newline when the motion runs out of words.
			target.Line--
			target.Byte = len(b.lines[b.lineIndex(target.Line)])
		}
		return target, nil
	default:
		return Position{}, ErrInvalidMotion
	}
}
