package core

// TextObject selects a paired region, tag, or word. Delimiter is a quote,
// either side of a bracket pair, 't' for a tag, or 'w' for a word. Around
// includes the paired delimiters or adjacent word whitespace.
type TextObject struct {
	Delimiter rune
	Around    bool
}

// Valid reports whether the text object is supported.
func (o TextObject) Valid() bool {
	open, _ := bracketPair(o.Delimiter)
	return open != 0 || isQuote(o.Delimiter) || o.Delimiter == 't' || o.Delimiter == 'w'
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
// A bracket or tag count selects an enclosing pair; quotes and words are uncounted.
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
	switch object.Delimiter {
	case 't':
		return b.tagObjectRange(from, object.Around, count)
	case 'w':
		if count != 1 {
			return operatorRange{}, false
		}
		return b.wordObjectRange(from, object.Around)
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

func (b *Buffer) wordObjectRange(from Position, around bool) (operatorRange, bool) {
	class := b.wordClassAt(from, false)
	if class == wordSpace || class == wordEmptyLine {
		return operatorRange{}, false
	}
	start := b.scanWordClassLeft(from, class)
	end := b.afterRune(b.wordEndAtOrAfter(from, false))
	if around {
		wordEnd := end
		for size := len(b.lineText(end.Line)); end.Byte < size && b.wordClassAt(end, false) == wordSpace; {
			end = b.afterRune(end)
		}
		if end == wordEnd {
			start = b.scanWordClassLeft(start, wordSpace)
		}
	}
	return operatorRange{start: start, end: end, cursor: start}, true
}

// scanWordClassLeft consumes adjacent runes of the given class on this line.
func (b *Buffer) scanWordClassLeft(p Position, class wordClass) Position {
	for p.Byte > 0 {
		prev := b.offsetRune(p, -1)
		if b.wordClassAt(prev, false) != class {
			break
		}
		p = prev
	}
	return p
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
		if lineNo > from.Line && len(opens) == 0 {
			break
		}
		for i, ch := range lineBrackets(b.lineText(lineNo)) {
			pastCursor := lineNo > from.Line || lineNo == from.Line && i > from.Byte
			if pastCursor && len(opens) == 0 {
				return Position{}, Position{}, false
			}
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
