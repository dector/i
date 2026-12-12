package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"

	"i/core"
	"i/internal/vim"
)

var (
	textStyle          = tcell.StyleDefault.Foreground(tcell.NewHexColor(0xe4dbd3)).Background(tcell.NewHexColor(0x252221))
	gutterStyle        = textStyle.Foreground(tcell.NewHexColor(0xa0958e))
	currentGutterStyle = textStyle.Foreground(tcell.NewHexColor(0xc9b8a9))
	statusStyle        = textStyle.Foreground(tcell.NewHexColor(0xdbcec4)).Background(tcell.NewHexColor(0x201d1c))
	selectionColor     = tcell.NewHexColor(0x53433c)
)

type editor struct {
	screen  tcell.Screen
	session *core.Session
	view    *core.View
	parser  vim.Parser

	top, left    int
	prompt       rune
	promptCount  int
	command      string
	message      string
	listing      []core.BufferStatus
	pasting      bool
	paste        strings.Builder
	indentSpaces bool
}

func (e *editor) draw() {
	e.screen.Fill(' ', textStyle)
	e.screen.HideCursor()
	defer e.screen.Show()
	width, height := e.screen.Size()
	if width < 1 || height < 1 {
		return
	}

	if e.listing != nil {
		for y, b := range e.listing {
			if y >= height-1 {
				break
			}
			active := " "
			if b.ID == e.view.Active() {
				active = ">"
			}
			e.drawText(y, fmt.Sprintf("%s %d %s%s", active, b.ID, b.Path, dirtyMark(b)), 0, width, textStyle)
		}
		status := e.message
		if status == "" {
			status = "Buffers — press any key to return"
		}
		e.drawStatus(status, 0, width, height)
		return
	}

	id, cursor := e.view.Active(), e.view.Cursor()
	col, cursorX, err := e.drawBuffer(id, cursor, width, height-1)
	if err != nil {
		e.message = err.Error()
	}
	if e.prompt != 0 {
		t := string(e.prompt) + e.command
		col := screenColumn(t)
		left := max(0, col-width+1)
		e.drawStatus(t, left, width, height)
		e.screen.ShowCursor(col-left, height-1)
		return
	}

	status := e.message
	var badge string
	var badgeStyle tcell.Style
	if status == "" {
		for _, b := range e.session.Buffers() {
			if b.ID == id {
				badge, badgeStyle = modeBadge(e.view.Mode())
				status = fmt.Sprintf("%s [%d] %s%s  %d:%d", badge, id, filepath.Base(b.Path), dirtyMark(b), cursor.Line+1, col+1)
				break
			}
		}
	}
	e.drawStatus(status, 0, width, height)
	e.drawText(height-1, badge, 0, width, badgeStyle)
	if pending := e.parser.Pending(); e.message == "" && pending != "" {
		hint := pending + " …"
		hintWidth := screenColumn(hint)
		if x := width - hintWidth; x > screenColumn(status) {
			e.drawLine(x, height-1, hint, 0, hintWidth, statusStyle, 0, 0)
		}
	}
	if cursorX >= 0 {
		e.screen.ShowCursor(cursorX, cursor.Line-e.top)
	}
}

func modeBadge(mode core.Mode) (string, tcell.Style) {
	switch mode {
	case core.Insert:
		return " INSERT ", statusStyle.Background(tcell.NewHexColor(0x44604b))
	case core.Visual:
		return " VISUAL ", statusStyle.Background(tcell.NewHexColor(0x40566b))
	case core.VisualLine:
		return " VISUAL LINE ", statusStyle.Background(tcell.NewHexColor(0x684a67))
	default:
		return " NORMAL ", statusStyle.Background(tcell.NewHexColor(0x75502f))
	}
}

// drawBuffer returns the cursor's text column and its screen x (-1 if hidden).
func (e *editor) drawBuffer(id core.BufferID, cursor core.Position, width, rows int) (int, int, error) {
	if rows < 1 {
		return 0, -1, nil
	}
	info, err := e.session.BufferInfo(id)
	if err != nil {
		return 0, -1, err
	}
	e.top = min(e.top, cursor.Line)
	e.top = max(e.top, cursor.Line-rows+1)
	lines, _, err := e.session.ReadLines(id, e.top, min(e.top+rows, info.LineCount))
	if err != nil {
		return 0, -1, err
	}

	gutter := len(strconv.Itoa(info.FileLineCount)) + 1 // digits and a space
	if gutter >= width {
		gutter = 0 // Always leave room for text.
	}
	textWidth := width - gutter
	col, cursorX := 0, -1
	if y := cursor.Line - e.top; y >= 0 && y < len(lines) && cursor.Byte <= len(lines[y]) {
		col = screenColumn(lines[y][:cursor.Byte])
		e.left = max(min(e.left, col), col-textWidth+1)
		cursorX = gutter + col - e.left
	}
	selection, visual := e.view.Selection()
	for y, line := range lines {
		lineNumber := e.top + y
		if gutter > 0 && lineNumber < info.FileLineCount {
			label := fmt.Sprintf("%*d", gutter-1, lineNumber+1)
			style := gutterStyle
			if lineNumber == cursor.Line {
				style = currentGutterStyle
			}
			e.drawText(y, label, 0, gutter-1, style)
		}
		start, end := selectedBytes(selection, visual, lineNumber, len(line))
		e.drawLine(gutter, y, line, e.left, textWidth, textStyle, start, end)
	}
	return col, cursorX, nil
}

func (e *editor) drawStatus(text string, left, width, height int) {
	for x := 0; x < width; x++ {
		e.screen.SetContent(x, height-1, ' ', nil, statusStyle)
	}
	e.drawText(height-1, text, left, width, statusStyle)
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
	e.drawLine(0, y, text, left, width, style, 0, 0)
}

func (e *editor) drawLine(origin, y int, text string, left, width int, style tcell.Style, start, end int) {
	col := 0
	highlight := style.Background(selectionColor)
	for i, r := range text {
		glyph, size := glyphAt(r, col)
		x := col - left
		if x >= width {
			return
		}
		selected := start <= i && i < end
		if r == '\t' && selected {
			for cell := max(0, x); cell < min(width, x+size); cell++ {
				e.screen.SetContent(origin+cell, y, ' ', nil, highlight)
			}
		} else if size > 0 && x >= 0 && x+size <= width && r != '\t' {
			glyphStyle := style
			if selected {
				glyphStyle = highlight
			}
			e.screen.SetContent(origin+x, y, glyph, nil, glyphStyle)
		}
		col += size
	}
	if x := col - left; x >= 0 && x < width && start <= len(text) && len(text) < end {
		e.screen.SetContent(origin+x, y, ' ', nil, highlight)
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
