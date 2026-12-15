package editor

import (
	"sort"
	"unicode"

	"i/core"
)

// A wrapped row is a slice of a logical line, with its original tab column.
type wrapRow struct {
	start, end, column int
}

func wrapLine(text string, width int) []wrapRow {
	var rows []wrapRow
	start, column := 0, 0
	for {
		end, col := len(text), column
		wordStart, wordColumn := start, column
		spaceBefore, seenWord := false, false
		for i, r := range text[start:] {
			i += start
			space := unicode.IsSpace(r)
			if !space && spaceBefore && seenWord {
				wordStart, wordColumn = i, col
			}
			_, size := glyphAt(r, col)
			if size > 0 && col-column+size > width && i > start {
				// Keep separators after a word on this row, even when the
				// right edge clips them. Don't make the next word split
				// just because a space wouldn't fit (e.g. "hello world").
				if space && seenWord {
					col += size
					spaceBefore = true
					continue
				}
				end = i
				if !space && wordStart > start {
					end, col = wordStart, wordColumn
				}
				break
			}
			col += size
			seenWord = seenWord || !space
			spaceBefore = space
		}
		rows = append(rows, wrapRow{start, end, column})
		if end == len(text) {
			return rows
		}
		start, column = end, col
	}
}

type wrappedLine struct {
	text string
	rev  core.Revision
	rows []wrapRow
}

type wrapPoint struct{ line, row int }

// Build layout on demand: drawing a viewport should not wrap the entire file.
type wrapLayout struct {
	session       *core.Session
	id            core.BufferID
	info          core.BufferInfo
	gutter, width int
	lines         map[int]wrappedLine
	err           error
}

func (e *Editor) newWrapLayout(id core.BufferID, width int) (*wrapLayout, error) {
	info, err := e.session.BufferInfo(id)
	if err != nil {
		return nil, err
	}
	gutter := bufferGutter(info.FileLineCount, width)
	return &wrapLayout{session: e.session, id: id, info: info, gutter: gutter, width: width - gutter, lines: make(map[int]wrappedLine)}, nil
}

func (w *wrapLayout) line(n int) wrappedLine {
	if line, ok := w.lines[n]; ok {
		return line
	}
	if w.err != nil {
		return wrappedLine{rows: []wrapRow{{}}}
	}
	lines, rev, err := w.session.ReadLines(w.id, n, n+1)
	if err != nil {
		w.err = err
		return wrappedLine{rows: []wrapRow{{}}}
	}
	line := wrappedLine{text: lines[0], rev: rev, rows: wrapLine(lines[0], w.width)}
	w.lines[n] = line
	return line
}

func (w *wrapLayout) point(pos core.Position) wrapPoint {
	line := min(max(pos.Line, 0), w.info.LineCount-1)
	rows := w.line(line).rows
	// A byte at a soft break belongs to the continuation row.
	row := sort.Search(len(rows), func(i int) bool { return rows[i].start > pos.Byte }) - 1
	return wrapPoint{line, max(0, row)}
}

func (w *wrapLayout) advance(p wrapPoint, delta int) (wrapPoint, int) {
	moved := 0
	for delta != 0 && w.err == nil {
		if delta > 0 {
			last := len(w.line(p.line).rows) - 1
			step := min(delta, last-p.row)
			p.row, moved, delta = p.row+step, moved+step, delta-step
			if delta == 0 || p.line == w.info.LineCount-1 {
				break
			}
			p.line, p.row, moved, delta = p.line+1, 0, moved+1, delta-1
		} else {
			step := min(-delta, p.row)
			p.row, moved, delta = p.row-step, moved-step, delta+step
			if delta == 0 || p.line == 0 {
				break
			}
			p.line, moved, delta = p.line-1, moved-1, delta+1
			p.row = len(w.line(p.line).rows) - 1
		}
	}
	return p, moved
}

func (w *wrapLayout) position(p wrapPoint) core.Position {
	return core.Position{Line: p.line, Byte: w.line(p.line).rows[p.row].start}
}

func (e *Editor) drawWrappedBuffer(id core.BufferID, path string, cursor core.Position, width, height int) (col, x, y int, err error) {
	if height < 1 {
		return 0, -1, -1, nil
	}
	w, err := e.newWrapLayout(id, width)
	if err != nil {
		return 0, -1, -1, err
	}
	current, top := w.point(cursor), w.point(e.wrapTop)
	first, _ := w.advance(current, 1-height)
	top = clampWrapTop(top, first, current)
	e.wrapTop = w.position(top)

	syntax := e.bufferSyntax(syntaxKey{id: id, path: path, revision: w.info.Revision})
	selection, visual := e.view.Selection()
	x, y = -1, -1
	for p, screenY := top, 0; screenY < height && w.err == nil; screenY++ {
		line := w.line(p.line)
		row := line.rows[p.row]
		if p == current {
			col = screenColumn(line.text[:min(cursor.Byte, len(line.text))])
			x, y = w.gutter+min(col-row.column, w.width-1), screenY
		}
		if p.row == 0 && p.line < w.info.FileLineCount {
			e.drawLineNumber(screenY, w.gutter, p.line, cursor.Line)
		}
		spans := syntax.spansAt(line.rev, p.line, line.text)
		if row.start > 0 {
			spans = spans[sort.Search(len(spans), func(i int) bool { return spans[i].end > row.start }):]
		}
		start, end := selectedBytes(selection, visual, p.line, len(line.text))
		e.drawLineSlice(w.gutter, screenY, line.text, row, row.column, w.width, textStyle, start, end, spans)
		var moved int
		p, moved = w.advance(p, 1)
		if moved == 0 {
			break
		}
	}
	return col, x, y, w.err
}

func clampWrapTop(top, first, current wrapPoint) wrapPoint {
	before := func(a, b wrapPoint) bool { return a.line < b.line || a.line == b.line && a.row < b.row }
	if before(top, first) {
		return first
	}
	if before(current, top) {
		return current
	}
	return top
}

func (e *Editor) moveWrapped(delta int, page bool) error {
	width, height := e.screen.Size()
	if width < 1 {
		return nil
	}
	w, err := e.newWrapLayout(e.view.Active(), width)
	if err != nil {
		return err
	}
	cursor := e.view.Cursor()
	current := w.point(cursor)
	target, moved := w.advance(current, delta)
	if w.err != nil || moved == 0 {
		return w.err
	}
	if e.wrapGoal == 0 {
		line := w.line(current.line)
		col := screenColumn(line.text[:min(cursor.Byte, len(line.text))]) - line.rows[current.row].column
		e.wrapGoal = min(col, w.width-1) + 1
	}
	line := w.line(target.line)
	row := line.rows[target.row]
	pos := core.Position{Line: target.line, Byte: row.start}
	col, goal := row.column, row.column+e.wrapGoal-1
	for i, r := range line.text[row.start:row.end] {
		if col > goal {
			break
		}
		pos.Byte = row.start + i
		_, size := glyphAt(r, col)
		col += size
	}
	if row.end == len(line.text) && col <= goal {
		pos.Byte = row.end
	}
	if page {
		first, _ := w.advance(current, 1-max(1, height-1))
		top := clampWrapTop(w.point(e.wrapTop), first, current)
		top, _ = w.advance(top, moved)
		e.wrapTop = w.position(top)
	}
	if w.err != nil {
		return w.err
	}
	return e.view.MoveTo(pos)
}
