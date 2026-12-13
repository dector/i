package editor

import "github.com/gdamore/tcell/v2"

type frameCell struct {
	glyph rune
	style tcell.Style
	width int // 0 for the trailing cell of a wide glyph.
}

// screenFrame holds the finished image before anything is written to tcell.
// Clearing and layering in this frame avoids dirtying cells whose final
// glyph and style haven't changed.
type screenFrame struct {
	cells   []frameCell
	width   int
	cursorX int
	cursorY int
}

func (f *screenFrame) reset(width, height int, style tcell.Style) {
	n := width * height
	if cap(f.cells) < n {
		f.cells = make([]frameCell, n)
	}
	f.cells = f.cells[:n]
	f.width = width
	f.cursorX, f.cursorY = -1, -1
	blank := frameCell{' ', style, 1}
	for i := range f.cells {
		f.cells[i] = blank
	}
}

// put writes a glyph that fits within a row. Remove any wide glyph that is
// partly covered, keeping the style of its now-exposed background cell.
func (f *screenFrame) put(x, y int, glyph rune, width int, style tcell.Style) {
	i := y*f.width + x
	if f.cells[i].width == 0 {
		f.cells[i-1].glyph, f.cells[i-1].width = ' ', 1
	} else if f.cells[i].width == 2 {
		f.cells[i+1].width = 1
	}
	if width == 2 {
		if f.cells[i+1].width == 2 {
			f.cells[i+2].width = 1
		}
		f.cells[i+1] = frameCell{' ', f.cells[i+1].style, 0}
	}
	f.cells[i] = frameCell{glyph, style, width}
}

func (f *screenFrame) present(screen tcell.Screen) {
	// Compare with tcell's back buffer, not a cached copy. It can change
	// independently of the editor (for example on a resize or host redraw).
	for y, start := 0, 0; start < len(f.cells); y, start = y+1, start+f.width {
		for x, cell := range f.cells[start : start+f.width] {
			glyph, style, _ := screen.Get(x, y)
			if style != cell.style || glyph != string(cell.glyph) {
				screen.Put(x, y, string(cell.glyph), cell.style)
			}
		}
	}
	if f.cursorX < 0 {
		screen.HideCursor()
	} else {
		screen.ShowCursor(f.cursorX, f.cursorY)
	}
}
