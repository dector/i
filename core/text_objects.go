package core

// TextObject selects the contents of a delimiter pair or tag, including the
// delimiters when Around is set. Delimiter is a quote, either side of a bracket
// pair, or 't' for a tag.
type TextObject struct {
	Delimiter rune
	Around    bool
}

// Valid reports whether the text object is supported.
func (o TextObject) Valid() bool {
	open, _ := bracketPair(o.Delimiter)
	return open != 0 || isQuote(o.Delimiter) || o.Delimiter == 't'
}

func bracketPair(delimiter rune) (open, close byte) {
	switch delimiter {
	case '(', ')':
		return '(', ')'
	case '[', ']':
		return '[', ']'
	case '{', '}':
		return '{', '}'
	case '<', '>':
		return '<', '>'
	}
	return 0, 0
}

func isQuote(ch rune) bool {
	return ch == '"' || ch == '\'' || ch == '`'
}

// OperateTextObject applies an operator to a text object in Normal mode.
// A bracket or tag count selects an enclosing pair; quotes support one pair only.
// If no pair matches, the buffer, view, and register are unchanged.
func (v *View) OperateTextObject(op Operator, object TextObject, count int) error {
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
	if v.mode != Normal {
		return nil
	}
	from := v.Cursor()
	if !b.text.validPosition(from) {
		return ErrInvalidRange
	}
	r, ok := b.text.textObjectRange(from, object, max(1, count))
	if !ok || (r.start == r.end && op != Change) {
		return nil
	}
	return v.applyOperator(b, op, r, false)
}

func (b *Buffer) textObjectRange(from Position, object TextObject, count int) (operatorRange, bool) {
	if object.Delimiter == 't' {
		return b.tagObjectRange(from, object.Around, count)
	}
	var start, end Position
	var ok bool
	if open, close := bracketPair(object.Delimiter); open != 0 {
		start, end, ok = b.enclosingBrackets(from, open, close, count)
	} else if count == 1 && isQuote(object.Delimiter) {
		start, end, ok = b.quotePair(from, byte(object.Delimiter))
	}
	if !ok {
		return operatorRange{}, false
	}
	if object.Around {
		end.Byte++
	} else {
		start.Byte++
	}
	return operatorRange{start: start, end: end, cursor: start}, true
}

func (b *Buffer) quotePair(from Position, quote byte) (Position, Position, bool) {
	line := b.lineText(from.Line)
	for i := 0; i < len(line); {
		left := nextQuote(line, i, quote)
		if left < 0 {
			break
		}
		right := nextQuote(line, left+1, quote)
		if right < 0 {
			break
		}
		if right >= from.Byte {
			return Position{Line: from.Line, Byte: left}, Position{Line: from.Line, Byte: right}, true
		}
		i = right + 1
	}
	return Position{}, Position{}, false
}

func nextQuote(line string, from int, quote byte) int {
	for i := from; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++ // Skip the escaped byte, including an escaped backslash.
		case quote:
			return i
		}
	}
	return -1
}

func (b *Buffer) enclosingBrackets(from Position, open, close byte, count int) (Position, Position, bool) {
	var opens []Position
	for lineNo := 0; lineNo < b.LineCount(); lineNo++ {
		line := b.lineText(lineNo)
		escaped := false
		for i := 0; i < len(line); i++ {
			pastCursor := lineNo > from.Line || lineNo == from.Line && i > from.Byte
			if pastCursor && len(opens) == 0 {
				return Position{}, Position{}, false
			}
			ch := line[i]
			if isQuote(rune(ch)) && !escaped {
				// Only skip complete same-line quotes, not the rest of a line
				// after a lone apostrophe or unfinished string.
				if end := nextQuote(line, i+1, ch); end >= 0 {
					i = end
					continue
				}
			}
			escaped = !escaped && ch == '\\'
			switch ch {
			case open:
				opens = append(opens, Position{Line: lineNo, Byte: i})
			case close:
				if len(opens) == 0 {
					continue
				}
				start := opens[len(opens)-1]
				opens = opens[:len(opens)-1]
				if (pastCursor || lineNo == from.Line && i == from.Byte) &&
					(start.Line < from.Line || start.Line == from.Line && start.Byte <= from.Byte) {
					count--
					if count == 0 {
						return start, Position{Line: lineNo, Byte: i}, true
					}
				}
			}
		}
	}
	return Position{}, Position{}, false
}
