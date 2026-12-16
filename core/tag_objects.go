package core

import "strings"

type tagToken struct {
	name       string
	start, end Position // Half-open tag bounds, including angle brackets.
	closing    bool
}

func (b *Buffer) tagObjectRange(from Position, around bool, count int) (operatorRange, bool) {
	var opens []tagToken
	var p Position
	for {
		tag, ok := b.nextTag(p)
		if !ok || (len(opens) == 0 && positionBefore(from, tag.start)) {
			return operatorRange{}, false
		}
		p = tag.end
		if !tag.closing {
			opens = append(opens, tag)
			continue
		}
		if len(opens) == 0 {
			continue
		}
		open := opens[len(opens)-1]
		if open.name != tag.name {
			// Do not match across malformed nesting or infer implicit closes.
			opens = opens[:0]
			continue
		}
		opens = opens[:len(opens)-1]
		if positionBefore(from, open.start) || !positionBefore(from, tag.end) {
			continue
		}
		count--
		if count == 0 {
			start, end := open.end, tag.start
			if around {
				start, end = open.start, tag.end
			}
			return operatorRange{start: start, end: end, cursor: start}, true
		}
	}
}

func positionBefore(a, b Position) bool {
	return a.Line < b.Line || a.Line == b.Line && a.Byte < b.Byte
}

// nextTag skips comments and self-closing tags; neither can enclose content.
func (b *Buffer) nextTag(p Position) (tagToken, bool) {
	for p.Line < b.LineCount() {
		line := b.lineText(p.Line)
		i := strings.IndexByte(line[p.Byte:], '<')
		if i < 0 {
			p = Position{Line: p.Line + 1}
			continue
		}
		p.Byte += i
		if strings.HasPrefix(line[p.Byte:], "<!--") {
			p.Byte += len("<!--")
			p = b.afterTagComment(p)
			continue
		}
		tag := b.readTag(p)
		if tag.name != "" {
			return tag, true
		}
		p = tag.end
	}
	return tagToken{}, false
}

func (b *Buffer) afterTagComment(p Position) Position {
	for p.Line < b.LineCount() {
		if i := strings.Index(b.lineText(p.Line)[p.Byte:], "-->"); i >= 0 {
			p.Byte += i + len("-->")
			return p
		}
		p = Position{Line: p.Line + 1}
	}
	return p
}

// readTag returns an empty name for anything to skip. In that case end is
// still the position at which to resume scanning.
func (b *Buffer) readTag(start Position) tagToken {
	line := b.lineText(start.Line)
	i := start.Byte + 1
	closing := i < len(line) && line[i] == '/'
	if closing {
		i++
	}
	nameStart := i
	if i >= len(line) || !tagNameStart(line[i]) {
		return tagToken{end: Position{Line: start.Line, Byte: start.Byte + 1}}
	}
	for i++; i < len(line) && tagNameByte(line[i]); i++ {
	}
	name := line[nameStart:i]
	if i < len(line) && !tagSpace(line[i]) && line[i] != '>' && line[i] != '/' {
		return tagToken{end: Position{Line: start.Line, Byte: i}}
	}

	var quote, last byte
	for row := start.Line; row < b.LineCount(); row++ {
		line := b.lineText(row)
		for ; i < len(line); i++ {
			ch := line[i]
			switch {
			case quote != 0:
				if ch == quote {
					quote = 0
				}
			case ch == '>':
				end := Position{Line: row, Byte: i + 1}
				if last == '/' {
					return tagToken{end: end}
				}
				return tagToken{name: name, start: start, end: end, closing: closing}
			case ch == '<' || closing && !tagSpace(ch):
				return tagToken{end: Position{Line: row, Byte: i}}
			case ch == '\'' || ch == '"':
				quote, last = ch, ch
			case !tagSpace(ch):
				last = ch
			}
		}
		i = 0
	}
	return tagToken{end: Position{Line: b.LineCount()}}
}

func tagNameStart(ch byte) bool {
	return ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch == '_'
}

func tagNameByte(ch byte) bool {
	return tagNameStart(ch) || ch >= '0' && ch <= '9' || ch == '-' || ch == ':' || ch == '.'
}

func tagSpace(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\r' || ch == '\f'
}
