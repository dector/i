package core

import "unicode/utf8"

// DeleteWord deletes the range selected by a word motion as one edit.
func (v *View) DeleteWord(motion WordMotion) error {
	return v.applyOperator(deleteOperator, motion, false)
}

// DeleteLine deletes the active line as one edit.
func (v *View) DeleteLine() error {
	return v.applyOperator(deleteOperator, WordStart, true)
}

// ChangeWord deletes a word range and enters Insert mode. Typing before
// leaving Insert mode is part of the same undo step.
func (v *View) ChangeWord(motion WordMotion) error {
	return v.applyOperator(changeOperator, motion, false)
}

// ChangeLine clears the active line and enters Insert mode on it.
func (v *View) ChangeLine() error {
	return v.applyOperator(changeOperator, WordStart, true)
}

type operator uint8

const (
	deleteOperator operator = iota
	changeOperator
)

func (v *View) applyOperator(op operator, motion WordMotion, wholeLine bool) error {
	r, err := v.selectOperatorRange(op, motion, wholeLine)
	if err != nil {
		return err
	}
	var group *changeGroup
	if op == changeOperator {
		group = new(changeGroup)
	}
	if _, err := v.session.replace(v.active, r.revision, r.start, r.end, "", group); err != nil {
		return err
	}
	v.cursors[v.active] = r.cursor
	if group != nil {
		v.mode, v.change = Insert, group
	}
	return nil
}

type operatorRange struct {
	start, end Position
	cursor     Position
	revision   Revision
}

func (v *View) selectOperatorRange(op operator, motion WordMotion, wholeLine bool) (operatorRange, error) {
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
		var r operatorRange
		if op == changeOperator {
			start := Position{Line: from.Line}
			end := Position{Line: from.Line, Byte: len(b.text.lines[b.text.lineIndex(from.Line)])}
			r = operatorRange{start: start, end: end, cursor: start}
		} else {
			r = b.text.lineDeleteRange(from.Line)
		}
		r.revision = b.revision
		return r, nil
	}
	end, err := b.text.wordOperatorEnd(op, from, motion)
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

func (b *Buffer) wordOperatorEnd(op operator, from Position, motion WordMotion) (Position, error) {
	switch motion {
	case WordStart, BigWordStart:
		big := motion == BigWordStart
		class := b.wordClassAt(from, big)
		if op == changeOperator && class != wordSpace && class != wordEmptyLine {
			// cw on a word stops at the end of that word, even if the
			// cursor is already on its last character.
			return b.afterRune(b.wordEndAtOrAfter(from, big)), nil
		}
		if op == deleteOperator && class == wordEmptyLine && from.Line+1 < b.LineCount() {
			// On an empty line dw removes the newline; cw inserts on that line.
			return Position{Line: from.Line + 1}, nil
		}
		target, found := b.nextWordStart(from, big)
		if !found || target.Line != from.Line {
			// dw at the end of a line deletes through the line's text, not its newline.
			return Position{Line: from.Line, Byte: len(b.lines[b.lineIndex(from.Line)])}, nil
		}
		return target, nil
	case WordEnd, BigWordEnd:
		target := b.nextWordEnd(from, motion == BigWordEnd)
		line := b.lines[b.lineIndex(target.Line)]
		if target.Line > from.Line && target.Line+1 == b.LineCount() && line == "" {
			// Don't include the final newline when the motion runs out of words.
			target.Line--
			target.Byte = len(b.lines[b.lineIndex(target.Line)])
		}
		return b.afterRune(target), nil
	default:
		return Position{}, ErrInvalidMotion
	}
}

func (b *Buffer) afterRune(p Position) Position {
	line := b.lines[b.lineIndex(p.Line)]
	if p.Byte < len(line) {
		_, size := utf8.DecodeRuneInString(line[p.Byte:])
		p.Byte += size
	}
	return p
}
