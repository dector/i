package core

import (
	"strings"
	"unicode/utf8"
)

// StartInsertAtFirstNonblank starts Insert mode just after the line's indentation.
func (v *View) StartInsertAtFirstNonblank() error {
	cursor, line, _, err := v.readCursor(v.Cursor())
	if err != nil {
		return err
	}
	cursor.Byte = len(leadingIndent(line))
	v.cursors[v.active] = cursor
	v.StartInsert()
	return nil
}

// StartAppend starts Insert mode after the cursor or at the end of its line.
func (v *View) StartAppend(atEnd bool) error {
	cursor, line, _, err := v.readCursor(v.Cursor())
	if err != nil {
		return err
	}
	if atEnd {
		cursor.Byte = len(line)
	} else if cursor.Byte < len(line) {
		_, size := utf8.DecodeRuneInString(line[cursor.Byte:])
		cursor.Byte += size
	}
	v.cursors[v.active] = cursor
	v.StartInsert()
	return nil
}

// InsertNewline splits the current line, carrying over its indentation.
func (v *View) InsertNewline() error {
	cursor, line, rev, err := v.readCursor(v.Cursor())
	if err != nil {
		return err
	}
	// When splitting inside the indentation, the suffix already contains
	// the whitespace after the cursor.
	return v.insertAt(cursor, rev, "\n"+leadingIndent(line[:cursor.Byte]), v.change)
}

func leadingIndent(line string) string {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return line[:i]
}

// DeleteWordBack deletes preceding whitespace and one word, or joins lines at column zero.
func (v *View) DeleteWordBack() error {
	cursor, line, rev, err := v.readCursor(v.Cursor())
	if err != nil {
		return err
	}
	if cursor.Byte == 0 {
		return v.Backspace()
	}
	start := cursor
	class := wordSpace
	for start.Byte > 0 {
		r, size := utf8.DecodeLastRuneInString(line[:start.Byte])
		prev := runeWordClass(r, false)
		if class != wordSpace && prev != class {
			break
		}
		start.Byte -= size
		class = prev
	}
	return v.deleteInsertRange(start, cursor, rev)
}

// DeleteToLineEnd deletes the rest of the line, or just its newline at the end.
func (v *View) DeleteToLineEnd() error {
	cursor, line, rev, err := v.readCursor(v.Cursor())
	if err != nil {
		return err
	}
	end := Position{Line: cursor.Line, Byte: len(line)}
	if cursor == end {
		info, err := v.session.BufferInfo(v.active)
		if err != nil {
			return err
		}
		if cursor.Line+1 >= info.LineCount {
			return nil
		}
		end = Position{Line: cursor.Line + 1}
	}
	return v.deleteInsertRange(cursor, end, rev)
}

// OpenLine inserts an indented line above or below the cursor and starts Insert mode.
func (v *View) OpenLine(above bool) error {
	cursor, line, rev, err := v.readCursor(v.Cursor())
	if err != nil {
		return err
	}
	indent := leadingIndent(line)
	at := Position{Line: cursor.Line}
	text := indent + "\n"
	if !above {
		at.Byte = len(line)
		text = "\n" + indent
		cursor.Line++
	}
	group := new(changeGroup)
	if _, err := v.session.replace(v.active, rev, at, at, text, group); err != nil {
		return err
	}
	cursor.Byte = len(indent)
	v.cursors[v.active] = cursor
	v.mode, v.change = Insert, group
	return nil
}

// ReplaceRunes replaces count code points on the current line as one edit.
func (v *View) ReplaceRunes(char rune, count int) error {
	if !utf8.ValidRune(char) || char == '\n' || char == '\r' {
		return ErrInvalidUTF8
	}
	cursor, line, rev, err := v.readCursor(v.Cursor())
	if err != nil {
		return err
	}
	count = max(1, count)
	end := cursor
	for range count {
		if end.Byte >= len(line) {
			return ErrInvalidRange
		}
		_, size := utf8.DecodeRuneInString(line[end.Byte:])
		end.Byte += size
	}
	if _, err := v.session.Replace(v.active, rev, cursor, end, strings.Repeat(string(char), count)); err != nil {
		return err
	}
	cursor.Byte += (count - 1) * utf8.RuneLen(char)
	v.cursors[v.active] = cursor
	return nil
}

// EndInsert leaves Insert mode with the cursor on the previous character,
// without stepping across a line break.
func (v *View) EndInsert() {
	cursor, text, _, err := v.readCursor(v.Cursor())
	if err == nil && cursor.Byte > 0 {
		_, size := utf8.DecodeLastRuneInString(text[:cursor.Byte])
		cursor.Byte -= size
		v.cursors[v.active] = cursor
	}
	v.SetMode(Normal)
}
