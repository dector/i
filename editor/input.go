package editor

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"i/core"
	"i/internal/vim"
)

func (e *Editor) key(event *tcell.EventKey) bool {
	if e.pasting {
		if e.view.Mode() == core.Insert {
			e.pasteKey(event)
		}
		return false
	}
	e.message = ""
	if e.listing != nil {
		e.listing = nil
		return false
	}
	if e.prompt != 0 {
		return e.promptKey(event)
	}
	if event.Key() == tcell.KeyCtrlS {
		if err := e.save(); err != nil {
			e.message = err.Error()
		}
		return false
	}

	key, ok := translateKey(event)
	if !ok {
		return false
	}
	input := e.parser.Feed(e.view.Mode(), key, event.Rune())
	wrappedArrow := e.softWrap && input.Action == vim.Move && (key == vim.Up || key == vim.Down)
	switch input.Action {
	case vim.Ignore, vim.HalfDown, vim.HalfUp, vim.PageDown, vim.PageUp, vim.CenterRow:
	default:
		if !wrappedArrow {
			e.wrapGoal = 0
		}
	}
	var err error
	switch input.Action {
	case vim.Move:
		if wrappedArrow {
			delta := input.Count
			if key == vim.Up {
				delta = -delta
			}
			err = e.moveWrapped(delta, false)
		} else {
			err = e.view.MoveMotion(input.Motion, input.Count)
		}
	case vim.EnterInsert:
		e.view.StartInsert()
	case vim.EnterInsertAtFirstNonblank:
		err = e.view.StartInsertAtFirstNonblank()
	case vim.AppendAfter, vim.AppendEnd:
		err = e.view.StartAppend(input.Action == vim.AppendEnd)
	case vim.EnterNormal:
		if e.view.Mode() == core.Insert {
			e.view.EndInsert()
		} else {
			e.view.SetMode(core.Normal)
		}
	case vim.InsertText:
		err = e.view.InsertText(input.Text)
	case vim.InsertNewline:
		err = e.view.InsertNewline()
	case vim.DeleteBack:
		err = e.view.Backspace()
	case vim.DeleteWordBack:
		err = e.view.DeleteWordBack()
	case vim.DeleteToLineEnd:
		err = e.view.DeleteToLineEnd()
	case vim.Operate:
		err = e.view.Operate(input.Operator, input.Motion, input.Count)
	case vim.OperateTextObject:
		err = e.view.OperateTextObject(input.Operator, input.TextObject, input.Count)
	case vim.SelectTextObject:
		err = e.view.SelectTextObject(input.TextObject, input.Count)
	case vim.ReplaceRune:
		err = e.view.ReplaceRunes(input.Rune, input.Count)
	case vim.OpenAbove, vim.OpenBelow:
		err = e.view.OpenLine(input.Action == vim.OpenAbove)
	case vim.Indent, vim.Outdent:
		err = e.view.ShiftIndent(input.Action == vim.Outdent, e.indentSpaces, input.Count)
	case vim.ToggleVisual, vim.ToggleVisualLine:
		e.view.ToggleVisual(input.Action == vim.ToggleVisualLine)
	case vim.ToggleWrap:
		e.softWrap = !e.softWrap
		if e.softWrap {
			e.wrapTop = core.Position{Line: e.top}
			e.message = "Soft wrap on"
		} else {
			e.top, e.left = e.wrapTop.Line, 0
			e.message = "Soft wrap off"
		}
	case vim.PasteBefore, vim.PasteAfter:
		err = e.view.Paste(input.Action == vim.PasteBefore, input.Count)
	case vim.Undo, vim.Redo:
		restore := e.view.Undo
		if input.Action == vim.Redo {
			restore = e.view.Redo
		}
		for range input.Count {
			if err = restore(); err != nil {
				break
			}
		}
	case vim.HalfDown, vim.HalfUp, vim.PageDown, vim.PageUp:
		err = e.scroll(input.Action, input.Count)
	case vim.CenterRow:
		err = e.centerRow()
	case vim.SearchPrompt:
		e.prompt, e.promptCount = input.Rune, input.Count
	case vim.SearchNext, vim.SearchPrevious:
		err = e.view.RepeatSearch(input.Action == vim.SearchPrevious, input.Count)
	case vim.Command:
		e.prompt = ':'
	}
	if err != nil {
		e.message = err.Error()
	}
	return false
}

func (e *Editor) pasteEvent(event *tcell.EventPaste) {
	if event.Start() {
		e.pasting = true
		return
	}
	if !e.pasting {
		return
	}
	e.pasting = false
	text := e.paste.String()
	e.paste.Reset()
	if text == "" {
		return
	}
	// The core uses logical LF breaks; preserve a pasted CRLF as one break.
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	e.message = ""
	e.wrapGoal = 0
	if err := e.view.InsertPastedText(text); err != nil {
		e.message = err.Error()
	}
}

func (e *Editor) pasteKey(event *tcell.EventKey) {
	switch event.Key() {
	case tcell.KeyRune:
		if !unicode.IsControl(event.Rune()) && event.Modifiers()&(tcell.ModAlt|tcell.ModCtrl) == 0 {
			e.paste.WriteRune(event.Rune())
		}
	case tcell.KeyTab:
		e.paste.WriteByte('\t')
	case tcell.KeyEnter:
		e.paste.WriteByte('\r')
	case tcell.KeyCtrlJ:
		e.paste.WriteByte('\n')
	}
}

func translateKey(event *tcell.EventKey) (vim.Key, bool) {
	switch event.Key() {
	case tcell.KeyRune:
		return vim.Rune, !unicode.IsControl(event.Rune()) && event.Modifiers()&(tcell.ModAlt|tcell.ModCtrl) == 0
	case tcell.KeyEsc:
		return vim.Escape, true
	case tcell.KeyEnter:
		return vim.Enter, true
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		return vim.Backspace, true
	case tcell.KeyTab:
		return vim.Tab, true
	case tcell.KeyLeft:
		return vim.Left, true
	case tcell.KeyDown:
		return vim.Down, true
	case tcell.KeyUp:
		return vim.Up, true
	case tcell.KeyRight:
		return vim.Right, true
	case tcell.KeyHome:
		return vim.Home, event.Modifiers() == tcell.ModNone
	case tcell.KeyEnd:
		return vim.End, event.Modifiers() == tcell.ModNone
	case tcell.KeyCtrlR:
		return vim.CtrlR, true
	case tcell.KeyCtrlD:
		return vim.CtrlD, true
	case tcell.KeyCtrlU:
		return vim.CtrlU, true
	case tcell.KeyCtrlF:
		return vim.CtrlF, true
	case tcell.KeyCtrlB:
		return vim.CtrlB, true
	case tcell.KeyCtrlW:
		return vim.CtrlW, true
	case tcell.KeyCtrlK:
		return vim.CtrlK, true
	default:
		return 0, false
	}
}

func (e *Editor) promptKey(event *tcell.EventKey) bool {
	key, ok := translateKey(event)
	if !ok {
		return false
	}
	switch key {
	case vim.Escape:
		e.prompt, e.command = 0, ""
	case vim.Enter:
		prompt, command := e.prompt, e.command
		e.prompt, e.command = 0, ""
		var quit bool
		var err error
		switch prompt {
		case ':':
			quit, err = e.runCommand(command)
		case 'f', 'F':
			err = e.view.FindOnLine(command, prompt == 'F', e.promptCount)
		default:
			err = e.view.Search(command, prompt == '?', e.promptCount)
		}
		if err != nil {
			e.message = err.Error()
		}
		return quit
	case vim.Backspace:
		if e.command == "" {
			e.prompt = 0
		} else {
			_, n := utf8.DecodeLastRuneInString(e.command)
			e.command = e.command[:len(e.command)-n]
		}
	case vim.Rune:
		e.command += string(event.Rune())
	}
	return false
}

func (e *Editor) scroll(action vim.Action, count int) error {
	_, height := e.screen.Size()
	rows := max(1, height-1)
	step := max(1, rows-2) // Keep two lines of context on a full page.
	if action == vim.HalfDown || action == vim.HalfUp {
		step = max(1, rows/2)
	}
	if e.softWrap {
		delta := step * count
		if action == vim.HalfUp || action == vim.PageUp {
			delta = -delta
		}
		return e.moveWrapped(delta, true)
	}
	info, err := e.session.BufferInfo(e.view.Active())
	if err != nil {
		return err
	}
	step = min(info.LineCount, step*count)
	motion, delta := core.ToDown, step
	if action == vim.HalfUp || action == vim.PageUp {
		motion, delta = core.ToUp, -step
	}
	if err := e.view.MoveMotion(motion, step); err != nil {
		return err
	}
	e.top = max(0, min(e.top+delta, info.LineCount-rows))
	return nil
}

func (e *Editor) centerRow() error {
	width, height := e.screen.Size()
	if width < 1 || height < 2 {
		return nil
	}
	middle := (height - 1) / 2 // Exclude the status row.
	cursor := e.view.Cursor()
	if !e.softWrap {
		e.top = max(0, cursor.Line-middle)
		return nil
	}
	w, err := e.newWrapLayout(e.view.Active(), width)
	if err != nil {
		return err
	}
	top, _ := w.advance(w.point(cursor), -middle)
	if w.err != nil {
		return w.err
	}
	e.wrapTop = w.position(top)
	return nil
}

func (e *Editor) runCommand(command string) (bool, error) {
	name, arg, _ := strings.Cut(strings.TrimSpace(command), " ")
	arg = strings.TrimSpace(arg)
	if e.options.SingleBuffer {
		switch name {
		case "", "set", "q", "q!", "w":
		default:
			return false, fmt.Errorf(":%s is unavailable in single-buffer mode", name)
		}
	}
	switch name {
	case "":
		return false, nil
	case "e", "b":
		var id core.BufferID
		var err error
		if name == "e" {
			if arg == "" {
				return false, fmt.Errorf("usage: :e <path>")
			}
			id, err = e.session.OpenFile(arg)
		} else {
			id, err = e.resolveBuffer(arg)
		}
		if err != nil {
			return false, err
		}
		if err := e.view.Select(id); err != nil {
			return false, err
		}
		e.top, e.left = 0, 0
		e.wrapTop = core.Position{}
		return false, nil
	case "set":
		arg = strings.Join(strings.Fields(arg), " ")
		switch arg {
		case "indent=tab":
			e.indentSpaces = false
		case "indent=4":
			e.indentSpaces = true
		case "syntax off":
			e.syntaxOff = true
			if e.syntax != nil {
				e.syntax.clear()
			}
		case "syntax-engine chroma":
			e.syntaxOff = false
		case "syntax-engine tree-sitter":
			return false, fmt.Errorf("syntax engine tree-sitter is not supported yet")
		default:
			return false, fmt.Errorf("usage: :set indent=tab|indent=4, :set syntax off, or :set syntax-engine chroma")
		}
		e.message = arg
		return false, nil
	case "ls", "w", "w+", "wq", "q", "q!":
		if arg != "" {
			return false, fmt.Errorf(":%s takes no arguments", name)
		}
	default:
		return false, fmt.Errorf("unknown command: %s", name)
	}

	if name == "ls" {
		e.listing = e.session.Buffers()
		return false, nil
	}
	if name == "q!" {
		if e.options.DisableForceQuit {
			return false, errors.New(":q! is disabled")
		}
		return true, nil
	}
	if name == "q" && e.options.SingleBuffer {
		return true, nil
	}
	if name == "w+" {
		path, err := e.session.SaveFileCopy(e.view.Active())
		if err != nil {
			return false, err
		}
		e.message = "Saved copy: " + filepath.Base(path)
		return false, nil
	}
	if name == "w" || name == "wq" {
		if err := e.save(); err != nil || name == "w" {
			return false, err
		}
	}
	var dirty []string
	for _, b := range e.session.Buffers() {
		if b.Dirty {
			dirty = append(dirty, b.Path)
		}
	}
	if len(dirty) != 0 {
		return false, fmt.Errorf("unsaved buffers: %s", strings.Join(dirty, ", "))
	}
	return true, nil
}

func (e *Editor) save() error {
	if e.options.SingleBuffer {
		if e.options.RequestSave == nil {
			return errors.New("saving is unavailable in single-buffer mode")
		}
		e.options.RequestSave()
		return nil
	}
	err := e.session.SaveFile(e.view.Active())
	if errors.Is(err, core.ErrFileChanged) {
		return fmt.Errorf("%w; use :w+ to save a copy", core.ErrFileChanged)
	}
	if err == nil {
		e.message = "Saved"
	}
	return err
}

func (e *Editor) resolveBuffer(arg string) (core.BufferID, error) {
	if arg == "" {
		return 0, fmt.Errorf("usage: :b <number|name>")
	}
	if num, err := strconv.ParseUint(arg, 10, 64); err == nil {
		return core.BufferID(num), nil
	}

	var matches []core.BufferStatus
	for _, b := range e.session.Buffers() {
		if b.Path != "" && filepath.Base(b.Path) == arg {
			matches = append(matches, b)
		}
	}
	switch len(matches) {
	case 0:
		return 0, fmt.Errorf("no open buffer named %q", arg)
	case 1:
		return matches[0].ID, nil
	default:
		e.listing = matches
		return 0, fmt.Errorf("ambiguous buffer name; press Esc, then use :b <number>")
	}
}
