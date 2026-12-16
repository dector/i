package core

import "iter"

func lineBrackets(line string) iter.Seq2[int, byte] {
	return func(yield func(int, byte) bool) {
		escaped := false
		for i := 0; i < len(line); i++ {
			ch := line[i]
			if isQuote(rune(ch)) && !escaped {
				// Skip complete same-line quotes, not the rest of a line
				// after a lone apostrophe or unfinished string.
				if end := nextQuote(line, i+1, ch); end >= 0 {
					i = end
					continue
				}
			}
			escaped = !escaped && ch == '\\'
			if open, _ := bracketPair(rune(ch)); open != 0 && !yield(i, ch) {
				return
			}
		}
	}
}

func (b *Buffer) matchingBracket(from Position) Position {
	for col, ch := range lineBrackets(b.lineText(from.Line)) {
		if col < from.Byte || ch == '<' || ch == '>' {
			continue
		}
		open, close := bracketPair(rune(ch))
		start, end, ok := b.enclosingBrackets(Position{Line: from.Line, Byte: col}, open, close, 1)
		if !ok {
			break
		}
		if ch == open {
			return end
		}
		return start
	}
	return from
}
