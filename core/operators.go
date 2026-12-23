package core

import (
	"errors"
	"unicode/utf8"
)

var ErrInvalidOperator = errors.New("invalid operator")

// Operator applies an editing action to a range selected by a motion.
type Operator uint8

const (
	Delete Operator = iota
	Change
	Yank
)

// Operate applies a counted operator as one edit. A change starts Insert
// mode and groups the following typing with the deletion.
func (v *View) Operate(op Operator, motion Motion, count int) error {
	if op != Delete && op != Change && op != Yank {
		return ErrInvalidOperator
	}
	s := v.session
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.buffers[v.active]
	if b == nil {
		return ErrUnknownBuffer
	}
	visual := v.mode == Visual || v.mode == VisualLine
	var r operatorRange
	if visual {
		if !b.text.validPosition(v.anchor) || !b.text.validPosition(v.Cursor()) {
			return ErrInvalidRange
		}
		selection := b.text.selection(v.anchor, v.Cursor(), v.mode == VisualLine)
		if selection.Linewise {
			r = b.text.lineOperatorRange(op, selection.Start.Line, selection.End.Line-1)
		} else {
			r = operatorRange{start: selection.Start, end: selection.End, cursor: selection.Start}
		}
	} else {
		var err error
		r, err = b.text.operatorRange(v.Cursor(), op, motion, max(1, count))
		if err != nil {
			return err
		}
	}

	return v.applyOperator(b, op, r, visual)
}

// applyOperator requires the session lock and a resolved range.
func (v *View) applyOperator(b *sessionBuffer, op Operator, r operatorRange, visual bool) error {
	var captured register
	if r.linewise {
		end := Position{Line: r.last, Byte: len(b.text.lineText(r.last))}
		captured = register{text: b.text.rangeText(Position{Line: r.first}, end), linewise: true}
	} else if r.start != r.end {
		captured = register{text: b.text.rangeText(r.start, r.end)}
	}
	var group *changeGroup
	if op == Change {
		group = new(changeGroup)
	}
	if op != Yank {
		if _, err := b.replace(r.start, r.end, "", group); err != nil {
			return err
		}
		v.cursors[v.active] = r.cursor
	} else if visual {
		v.cursors[v.active] = r.start
	}
	if captured.linewise || captured.text != "" {
		v.session.unnamed = captured
	}
	if group != nil {
		v.mode, v.change = Insert, group
	} else if visual {
		v.SetMode(Normal)
	}
	return nil
}

type operatorRange struct {
	start, end  Position
	cursor      Position
	first, last int
	linewise    bool
}

func (b *Buffer) operatorRange(from Position, op Operator, motion Motion, count int) (operatorRange, error) {
	if !b.validPosition(from) {
		return operatorRange{}, ErrInvalidRange
	}
	r := operatorRange{start: from, end: from, cursor: from}
	if motion == WholeLine || motion == ToFirstNonblank {
		last := from.Line + min(count-1, b.LineCount()-1-from.Line)
		return b.lineOperatorRange(op, from.Line, last), nil
	}
	if motion == WordStart || motion == BigWordStart || motion == WordEnd || motion == BigWordEnd {
		r.end = b.wordOperatorEnd(op, from, motion, count)
		return r, nil
	}

	target, err := b.motionTarget(from, motion, count)
	if err != nil {
		return operatorRange{}, err
	}
	switch motion {
	case ToLeft, ToLineStart, PrevWordStart, PrevBigWordStart:
		r.start, r.cursor = target, target
	case ToLineNumber, ToLastLine:
		return b.lineOperatorRange(op, min(from.Line, target.Line), max(from.Line, target.Line)), nil
	case ToRight:
		r.end = target
		if op == Delete && from != target && target.Byte == len(b.lineText(from.Line)) {
			// x and dl leave the cursor on the last remaining character.
			r.cursor = b.offsetRune(from, -1)
		}
	case ToLineEnd:
		r.end = b.afterRune(target)
	case ToUp, ToDown:
		if from.Line != target.Line {
			return b.lineOperatorRange(op, min(from.Line, target.Line), max(from.Line, target.Line)), nil
		}
	}
	return r, nil
}

func (b *Buffer) lineOperatorRange(op Operator, first, last int) operatorRange {
	r := operatorRange{start: Position{Line: first}, cursor: Position{Line: first}, first: first, last: last, linewise: true}
	r.end = Position{Line: last, Byte: len(b.lineText(last))}
	if op != Delete {
		return r
	}
	if last+1 < b.LineCount() {
		r.end = Position{Line: last + 1}
		if first > 0 && last+2 == b.LineCount() && b.lineText(last+1) == "" {
			r.cursor.Line--
		}
	} else if first > 0 {
		// With no following line break, consume the preceding one instead.
		r.start = Position{Line: first - 1, Byte: len(b.lineText(first - 1))}
		r.cursor.Line--
	}
	return r
}

func (b *Buffer) wordOperatorEnd(op Operator, from Position, motion Motion, count int) Position {
	if motion == WordStart || motion == BigWordStart {
		big := motion == BigWordStart
		for range count - 1 {
			next, ok := b.nextWordStart(from, big)
			if !ok {
				return Position{Line: next.Line, Byte: len(b.lineText(next.Line))}
			}
			from = next
		}
		class := b.wordClassAt(from, big)
		if op == Change && class != wordSpace && class != wordEmptyLine {
			// cw stops at the end of the current word, even on its last rune.
			return b.afterRune(b.wordEndAtOrAfter(from, big))
		}
		if op == Delete && class == wordEmptyLine && from.Line+1 < b.LineCount() {
			return Position{Line: from.Line + 1}
		}
		target, found := b.nextWordStart(from, big)
		if !found || target.Line != from.Line {
			// dw at the end of a line deletes text but leaves its newline.
			return Position{Line: from.Line, Byte: len(b.lineText(from.Line))}
		}
		return target
	}

	target, _ := b.motionTarget(from, motion, count)
	if target.Line > from.Line && target.Line+1 == b.LineCount() && b.lineText(target.Line) == "" {
		// Don't include the final newline when the motion runs out of words.
		target.Line--
		target.Byte = len(b.lineText(target.Line))
	}
	return b.afterRune(target)
}

func (b *Buffer) afterRune(p Position) Position {
	line := b.lineText(p.Line)
	if p.Byte < len(line) {
		_, size := utf8.DecodeRuneInString(line[p.Byte:])
		p.Byte += size
	}
	return p
}
