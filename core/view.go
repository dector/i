package core

import "unicode/utf8"

// Mode is the editing mode of a view.
type Mode uint8

const (
	Normal Mode = iota
	Insert
	Visual
	VisualLine
)

// View owns the active buffer, mode, and remembered positions for one UI.
// A view is driven by a single UI event loop.
type View struct {
	session *Session
	active  BufferID
	cursors map[BufferID]Position
	mode    Mode
	anchor  Position
	change  *changeGroup

	searchPattern  string
	searchBackward bool
}

func NewView(session *Session) *View {
	return &View{session: session, cursors: make(map[BufferID]Position)}
}

func (v *View) Select(id BufferID) error {
	if _, err := v.session.BufferInfo(id); err != nil {
		return err
	}
	v.active = id
	v.SetMode(Normal)
	return nil
}

// Session returns the session whose buffers this view displays.
func (v *View) Session() *Session { return v.session }

func (v *View) Active() BufferID { return v.active }
func (v *View) Cursor() Position { return v.cursors[v.active] }
func (v *View) Mode() Mode       { return v.mode }

func (v *View) SetMode(m Mode) {
	v.mode = m
	v.change = nil
}

// Move moves by one line or one UTF-8 code point in the given direction.
func (v *View) Move(lineStep, runeStep int) error {
	cursor := v.Cursor()
	cursor.Line += lineStep
	cursor, line, _, err := v.readCursor(cursor)
	if err != nil {
		return err
	}
	switch {
	case runeStep < 0 && cursor.Byte > 0:
		_, size := utf8.DecodeLastRuneInString(line[:cursor.Byte])
		cursor.Byte -= size
	case runeStep > 0 && cursor.Byte < len(line):
		_, size := utf8.DecodeRuneInString(line[cursor.Byte:])
		cursor.Byte += size
	}
	v.cursors[v.active] = cursor
	return nil
}

// MoveTo moves to a logical line and UTF-8 byte position, clamped to the buffer.
func (v *View) MoveTo(pos Position) error {
	cursor, _, _, err := v.readCursor(pos)
	if err == nil {
		v.cursors[v.active] = cursor
	}
	return err
}

// MoveMotion applies a counted motion to the view's active cursor.
func (v *View) MoveMotion(motion Motion, count int) error {
	s := v.session
	s.mu.RLock()
	defer s.mu.RUnlock()
	b := s.buffers[v.active]
	if b == nil {
		return ErrUnknownBuffer
	}
	target, err := b.text.motionTarget(v.Cursor(), motion, count)
	if err != nil {
		return err
	}
	if v.mode == Insert && motion == ToLineEnd {
		target = b.text.afterRune(target)
	}
	v.cursors[v.active] = target
	return nil
}

// MoveWord applies a single word motion to the view's active cursor.
func (v *View) MoveWord(motion WordMotion) error {
	return v.MoveMotion(motion, 1)
}

// StartInsert begins an undo group for the upcoming typing.
func (v *View) StartInsert() {
	v.mode, v.change = Insert, new(changeGroup)
}

func (v *View) InsertText(text string) error {
	return v.insertText(text, v.change)
}

// InsertPastedText inserts literal text as a separate undo step from typing.
func (v *View) InsertPastedText(text string) error {
	return v.insertText(text, nil)
}

func (v *View) insertText(text string, group *changeGroup) error {
	cursor, _, rev, err := v.readCursor(v.Cursor())
	if err != nil {
		return err
	}
	return v.insertAt(cursor, rev, text, group)
}

func (v *View) insertAt(cursor Position, rev Revision, text string, group *changeGroup) error {
	if _, err := v.session.replace(v.active, rev, cursor, cursor, text, group); err != nil {
		return err
	}
	v.cursors[v.active] = endOfText(cursor, text)
	return nil
}

func (v *View) Backspace() error {
	cursor, line, rev, err := v.readCursor(v.Cursor())
	if err != nil {
		return err
	}
	start := cursor
	if start.Byte > 0 {
		_, size := utf8.DecodeLastRuneInString(line[:start.Byte])
		start.Byte -= size
	} else if start.Line > 0 {
		start.Line--
		lines, _, err := v.session.ReadLines(v.active, start.Line, start.Line+1)
		if err != nil {
			return err
		}
		start.Byte = len(lines[0])
	} else {
		return nil
	}
	return v.deleteInsertRange(start, cursor, rev)
}

func (v *View) deleteInsertRange(start, end Position, rev Revision) error {
	if _, err := v.session.replace(v.active, rev, start, end, "", v.change); err != nil {
		return err
	}
	v.cursors[v.active] = start
	return nil
}

func (v *View) Undo() error { return v.restore(false) }
func (v *View) Redo() error { return v.restore(true) }

func (v *View) restore(redo bool) error {
	info, err := v.session.BufferInfo(v.active)
	if err != nil {
		return err
	}
	_, cursor, err := v.session.restore(v.active, info.Revision, redo)
	if err != nil {
		return err
	}
	v.cursors[v.active] = cursor
	return nil
}

func (v *View) readCursor(cursor Position) (Position, string, Revision, error) {
	info, err := v.session.BufferInfo(v.active)
	if err != nil {
		return Position{}, "", 0, err
	}
	cursor.Line = max(0, min(cursor.Line, info.LineCount-1))
	lines, rev, err := v.session.ReadLines(v.active, cursor.Line, cursor.Line+1)
	if err != nil {
		return Position{}, "", 0, err
	}
	line := lines[0]
	cursor.Byte = max(0, min(cursor.Byte, len(line)))
	for cursor.Byte < len(line) && !utf8.RuneStart(line[cursor.Byte]) {
		cursor.Byte--
	}
	return cursor, line, rev, nil
}
