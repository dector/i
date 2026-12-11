package main

import (
	"fmt"
	"path/filepath"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"

	"i/core"
	"i/internal/vim"
)

type editor struct {
	screen  tcell.Screen
	session *core.Session
	view    *core.View
	parser  vim.Parser

	top, left   int
	prompt      rune
	promptCount int
	command     string
	message     string
	listing     bool
}

func (e *editor) draw() {
	e.screen.Clear()
	e.screen.HideCursor()
	defer e.screen.Show()
	width, height := e.screen.Size()
	if width < 1 || height < 1 {
		return
	}

	buffers := e.session.Buffers()
	if e.listing {
		for y, b := range buffers {
			if y >= height-1 {
				break
			}
			active := " "
			if b.ID == e.view.Active() {
				active = ">"
			}
			e.drawText(y, fmt.Sprintf("%s %d %s%s", active, b.ID, b.Path, dirtyMark(b)), 0, width, tcell.StyleDefault)
		}
		e.drawStatus("Buffers — press any key to return", width, height)
		return
	}

	id, cursor := e.view.Active(), e.view.Cursor()
	cursorX, visible, err := e.drawBuffer(id, cursor, width, height-1)
	if err != nil {
		e.message = err.Error()
	}
	if e.prompt != 0 {
		t := string(e.prompt) + e.command
		col := screenColumn(t)
		left := max(0, col-width+1)
		e.drawText(height-1, t, left, width, tcell.StyleDefault.Reverse(true))
		e.screen.ShowCursor(col-left, height-1)
		return
	}

	status := e.message
	if status == "" {
		mode := "NORMAL"
		switch e.view.Mode() {
		case core.Insert:
			mode = "INSERT"
		case core.Visual:
			mode = "VISUAL"
		case core.VisualLine:
			mode = "VISUAL LINE"
		}
		for _, b := range buffers {
			if b.ID == id {
				status = fmt.Sprintf(" %s  [%d] %s%s  %d:%d", mode, id, filepath.Base(b.Path), dirtyMark(b), cursor.Line+1, cursorX+1)
				break
			}
		}
	}
	e.drawStatus(status, width, height)
	if visible {
		e.screen.ShowCursor(cursorX-e.left, cursor.Line-e.top)
	}
}

func (e *editor) drawBuffer(id core.BufferID, cursor core.Position, width, rows int) (int, bool, error) {
	if rows < 1 {
		return 0, false, nil
	}
	info, err := e.session.BufferInfo(id)
	if err != nil {
		return 0, false, err
	}
	e.top = min(e.top, cursor.Line)
	e.top = max(e.top, cursor.Line-rows+1)
	lines, _, err := e.session.ReadLines(id, e.top, min(e.top+rows, info.LineCount))
	if err != nil {
		return 0, false, err
	}

	col, visible := 0, false
	if y := cursor.Line - e.top; y >= 0 && y < len(lines) && cursor.Byte <= len(lines[y]) {
		col = screenColumn(lines[y][:cursor.Byte])
		e.left = max(min(e.left, col), col-width+1)
		visible = true
	}
	selection, visual := e.view.Selection()
	for y, line := range lines {
		lineNumber := e.top + y
		start, end := selectedBytes(selection, visual, lineNumber, len(line))
		e.drawLine(y, line, e.left, width, tcell.StyleDefault, start, end)
	}
	return col, visible, nil
}

func (e *editor) drawStatus(text string, width, height int) {
	style := tcell.StyleDefault.Reverse(true)
	for x := 0; x < width; x++ {
		e.screen.SetContent(x, height-1, ' ', nil, style)
	}
	e.drawText(height-1, text, 0, width, style)
}

func selectedBytes(s core.Selection, visual bool, line, length int) (int, int) {
	if !visual || line < s.Start.Line || line > s.End.Line || s.Linewise && line == s.End.Line {
		return 0, 0
	}
	start, end := 0, length+1 // The extra cell represents a selected line break.
	if !s.Linewise && line == s.Start.Line {
		start = s.Start.Byte
	}
	if !s.Linewise && line == s.End.Line {
		end = s.End.Byte
	}
	return start, end
}

func (e *editor) drawText(y int, text string, left, width int, style tcell.Style) {
	e.drawLine(y, text, left, width, style, 0, 0)
}

func (e *editor) drawLine(y int, text string, left, width int, style tcell.Style, start, end int) {
	col := 0
	highlight := style.Reverse(true)
	for i, r := range text {
		glyph, size := glyphAt(r, col)
		x := col - left
		if x >= width {
			return
		}
		selected := start <= i && i < end
		if r == '\t' && selected {
			for cell := max(0, x); cell < min(width, x+size); cell++ {
				e.screen.SetContent(cell, y, ' ', nil, highlight)
			}
		} else if size > 0 && x >= 0 && x+size <= width && r != '\t' {
			glyphStyle := style
			if selected {
				glyphStyle = highlight
			}
			e.screen.SetContent(x, y, glyph, nil, glyphStyle)
		}
		col += size
	}
	if x := col - left; x >= 0 && x < width && start <= len(text) && len(text) < end {
		e.screen.SetContent(x, y, ' ', nil, highlight)
	}
}

func screenColumn(text string) int {
	col := 0
	for _, r := range text {
		_, size := glyphAt(r, col)
		col += size
	}
	return col
}

func glyphAt(r rune, col int) (rune, int) {
	if r == '\t' {
		return ' ', 4 - col%4
	}
	if unicode.IsControl(r) {
		return '�', 1
	}
	return r, runewidth.RuneWidth(r)
}

func dirtyMark(b core.BufferStatus) string {
	if b.Dirty {
		return " [+]"
	}
	return ""
}
