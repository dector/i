package core

import (
	"errors"
	"strings"
)

var (
	ErrEmptyRegister = errors.New("nothing to paste")
	ErrPasteTooLarge = errors.New("repeated paste exceeds 64 MiB")
)

type register struct {
	text     string
	linewise bool
}

// Paste inserts the unnamed register before or after the cursor as one edit.
func (v *View) Paste(before bool, count int) error {
	s := v.session
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.buffers[v.active]
	if b == nil {
		return ErrUnknownBuffer
	}
	r := s.unnamed
	if !r.linewise && r.text == "" {
		return ErrEmptyRegister
	}
	pos := v.Cursor()
	if !b.text.validPosition(pos) {
		return ErrInvalidRange
	}
	count = max(1, count)
	if count > 1 && count > (64<<20)/(len(r.text)+1) {
		return ErrPasteTooLarge
	}
	if r.linewise {
		return v.pasteLines(b, pos, r.text, before, count)
	}
	if !before {
		pos = b.text.afterRune(pos)
	}
	text := strings.Repeat(r.text, count)
	if _, err := b.replace(pos, pos, text, nil); err != nil {
		return err
	}
	v.cursors[v.active] = b.text.offsetRune(endOfText(pos, text), -1)
	return nil
}

func (v *View) pasteLines(b *sessionBuffer, pos Position, registerText string, before bool, count int) error {
	pos.Byte = 0
	cursor := pos
	text := strings.Repeat(registerText+"\n", count)
	switch {
	case b.text.LineCount() == 1 && b.text.lineText(0) == "":
		text = strings.TrimSuffix(text, "\n")
	case before:
	case pos.Line+1 < b.text.LineCount():
		pos.Line++
		cursor = pos
	default:
		pos.Byte = len(b.text.lineText(pos.Line))
		cursor.Line++
		text = "\n" + strings.TrimSuffix(text, "\n")
	}
	if _, err := b.replace(pos, pos, text, nil); err != nil {
		return err
	}
	v.cursors[v.active] = cursor
	return nil
}
