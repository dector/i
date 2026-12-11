package core

import (
	"strings"
	"unicode/utf8"
)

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

// OpenLine inserts a line above or below the cursor and starts Insert mode.
func (v *View) OpenLine(above bool) error {
	cursor, line, rev, err := v.readCursor(v.Cursor())
	if err != nil {
		return err
	}
	at := Position{Line: cursor.Line}
	if !above {
		at.Byte = len(line)
	}
	group := new(changeGroup)
	if _, err := v.session.replace(v.active, rev, at, at, "\n", group); err != nil {
		return err
	}
	if !above {
		at = Position{Line: at.Line + 1}
	}
	v.cursors[v.active] = at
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
