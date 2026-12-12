package editor

import (
	"fmt"
	"path/filepath"
	"strconv"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"

	"i/core"
)

var (
	textStyle          = tcell.StyleDefault.Foreground(tcell.NewHexColor(0xe4dbd3)).Background(tcell.NewHexColor(0x252221))
	gutterStyle        = textStyle.Foreground(tcell.NewHexColor(0xa0958e))
	currentGutterStyle = textStyle.Foreground(tcell.NewHexColor(0xc9b8a9))
	statusStyle        = textStyle.Foreground(tcell.NewHexColor(0xdbcec4)).Background(tcell.NewHexColor(0x201d1c))
	unsavedColor       = tcell.NewHexColor(0xff8747)
	selectionColor     = tcell.NewHexColor(0x53433c)
)

// Draw paints the entire screen and updates the cursor without flushing.
// The caller decides when to call Screen.Show or Screen.Sync.
func (e *Editor) Draw() {
	if e.pasting {
		return
	}
	e.screen.Fill(' ', textStyle)
	e.screen.HideCursor()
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
			prefix := fmt.Sprintf("%s %d ", active, b.ID)
			label := prefix + b.Path
			mark := -1
			if b.Dirty {
				label, mark = markedFilename(prefix, b.Path, width)
			}
			e.drawText(y, label, 0, width, textStyle)
			e.drawUnsavedMark(mark, y, textStyle)
		}
		status := e.message
		if status == "" {
			status = "Buffers — press any key to return"
		}
		e.drawStatus(status, 0, width, height)
		return
	}

	id, cursor := e.view.Active(), e.view.Cursor()
	var active core.BufferStatus
	for _, b := range e.session.Buffers() {
		if b.ID == id {
			active = b
			break
		}
	}
	col, cursorX, err := e.drawBuffer(id, active.Path, cursor, width, height-1)
	if err != nil {
		e.message = err.Error()
	}
	statusWidth := width
	mark := -1
	if active.Dirty && (e.prompt != 0 || e.message != "") {
		// With no filename on this row, keep the mark at the right edge.
		mark = width - 1
		statusWidth = mark
		if statusWidth > 1 {
			statusWidth--
			e.screen.SetContent(statusWidth, height-1, ' ', nil, statusStyle)
		}
	}
	if e.prompt != 0 {
		t := string(e.prompt) + e.command
		col := screenColumn(t)
		left := max(0, col-statusWidth+1)
		e.drawStatus(t, left, statusWidth, height)
		e.drawUnsavedMark(mark, height-1, statusStyle)
		if statusWidth > 0 {
			e.screen.ShowCursor(col-left, height-1)
		}
		return
	}

	status := e.message
	var badge string
	var badgeStyle tcell.Style
	if status == "" && active.ID != 0 {
		badge, badgeStyle = modeBadge(e.view.Mode())
		prefix := fmt.Sprintf("%s [%d] ", badge, id)
		name := filepath.Base(active.Path)
		status = prefix + name
		if active.Dirty {
			status, mark = markedFilename(prefix, name, width)
			if mark == 0 {
				badge = ""
			}
		}
		status += fmt.Sprintf("  %d:%d", cursor.Line+1, col+1)
	}
	e.drawStatus(status, 0, statusWidth, height)
	e.drawText(height-1, badge, 0, statusWidth, badgeStyle)
	e.drawUnsavedMark(mark, height-1, statusStyle)
	if pending := e.parser.Pending(); e.message == "" && pending != "" {
		hint := pending + " …"
		hintWidth := screenColumn(hint)
		if x := statusWidth - hintWidth; x > screenColumn(status) {
			e.drawLine(x, height-1, hint, 0, hintWidth, statusStyle, 0, 0, nil)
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
func (e *Editor) drawBuffer(id core.BufferID, path string, cursor core.Position, width, rows int) (int, int, error) {
	if rows < 1 {
		return 0, -1, nil
	}
	info, err := e.session.BufferInfo(id)
	if err != nil {
		return 0, -1, err
	}
	e.top = min(e.top, cursor.Line)
	e.top = max(e.top, cursor.Line-rows+1)
	lines, rev, err := e.session.ReadLines(id, e.top, min(e.top+rows, info.LineCount))
	if err != nil {
		return 0, -1, err
	}
	syntax := e.syntaxLines(id, path, info.LineCount, rev)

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
		var spans []syntaxSpan
		if lineNumber < len(syntax) {
			spans = syntax[lineNumber]
		}
		start, end := selectedBytes(selection, visual, lineNumber, len(line))
		e.drawLine(gutter, y, line, e.left, textWidth, textStyle, start, end, spans)
	}
	return col, cursorX, nil
}

func (e *Editor) drawStatus(text string, left, width, height int) {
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

func (e *Editor) drawText(y int, text string, left, width int, style tcell.Style) {
	e.drawLine(0, y, text, left, width, style, 0, 0, nil)
}

func (e *Editor) drawLine(origin, y int, text string, left, width int, style tcell.Style, start, end int, spans []syntaxSpan) {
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
			for len(spans) > 0 && spans[0].end <= i {
				spans = spans[1:]
			}
			if len(spans) > 0 && spans[0].start <= i {
				glyphStyle = glyphStyle.Foreground(spans[0].color)
			}
			if selected {
				glyphStyle = glyphStyle.Background(selectionColor)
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

// markedFilename returns the label and the screen column of its asterisk.
func markedFilename(prefix, name string, width int) (string, int) {
	if end := screenColumn(prefix + name); end < width {
		return prefix + name + "*", end
	}
	if start := screenColumn(prefix); start+1 < width {
		return prefix + "*" + name, start
	}
	// Drop the prefix if it would hide the mark or leave no room for the name.
	return "*" + name, 0
}

func (e *Editor) drawUnsavedMark(x, y int, style tcell.Style) {
	if x >= 0 {
		e.screen.SetContent(x, y, '*', nil, style.Foreground(unsavedColor).Bold(true))
	}
}
