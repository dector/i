package core

// Selection is the active half-open Visual range. For linewise selections,
// Start and End are line boundaries with zero byte offsets.
type Selection struct {
	Start, End Position
	Linewise   bool
}

// ToggleVisual starts a selection, changes its kind, or exits Visual mode.
func (v *View) ToggleVisual(linewise bool) {
	mode := Visual
	if linewise {
		mode = VisualLine
	}
	if v.mode == mode {
		v.SetMode(Normal)
		return
	}
	if v.mode != Visual && v.mode != VisualLine {
		v.anchor = v.Cursor()
	}
	v.SetMode(mode)
}

// SelectTextObject replaces the Visual selection with a characterwise object.
// A missing or empty object leaves the current selection unchanged.
func (v *View) SelectTextObject(object TextObject, count int) error {
	if v.mode != Visual && v.mode != VisualLine {
		return nil
	}
	s := v.session
	s.mu.RLock()
	defer s.mu.RUnlock()
	b := s.buffers[v.active]
	if b == nil {
		return ErrUnknownBuffer
	}
	from := v.Cursor()
	if !b.text.validPosition(from) {
		return ErrInvalidRange
	}
	r, ok := b.text.textObjectRange(from, object, max(1, count))
	if !ok || r.start == r.end {
		return nil
	}
	// Convert the half-open object end to the inclusive Visual cursor.
	end := r.end
	if end.Byte == 0 {
		end.Line--
		end.Byte = len(b.text.lineText(end.Line)) // Select the line break.
	} else {
		end = b.text.offsetRune(end, -1)
	}
	v.anchor, v.cursors[v.active] = r.start, end
	v.SetMode(Visual)
	return nil
}

// Selection returns the range the UI should highlight.
func (v *View) Selection() (Selection, bool) {
	if v.mode != Visual && v.mode != VisualLine {
		return Selection{}, false
	}
	s := v.session
	s.mu.RLock()
	defer s.mu.RUnlock()
	b := s.buffers[v.active]
	if b == nil || !b.text.validPosition(v.anchor) || !b.text.validPosition(v.Cursor()) {
		return Selection{}, false
	}
	return b.text.selection(v.anchor, v.Cursor(), v.mode == VisualLine), true
}

func (b *Buffer) selection(a, z Position, linewise bool) Selection {
	if z.Line < a.Line || z.Line == a.Line && z.Byte < a.Byte {
		a, z = z, a
	}
	if linewise {
		return Selection{Start: Position{Line: a.Line}, End: Position{Line: z.Line + 1}, Linewise: true}
	}
	end := b.afterRune(z)
	if end == z && z.Line+1 < b.LineCount() {
		end = Position{Line: z.Line + 1}
	}
	return Selection{Start: a, End: end}
}
