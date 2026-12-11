package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"i/core"
	"i/internal/vim"
)

func (e *editor) key(event *tcell.EventKey) bool {
	e.message = ""
	if e.listing {
		e.listing = false
		return false
	}
	if e.prompt {
		return e.promptKey(event)
	}

	key, ok := translateKey(event)
	if !ok {
		return false
	}
	input := e.parser.Feed(e.view.Mode(), key, event.Rune())
	var err error
	switch input.Action {
	case vim.MoveLeft:
		err = e.view.Move(0, -1)
	case vim.MoveDown:
		err = e.view.Move(1, 0)
	case vim.MoveUp:
		err = e.view.Move(-1, 0)
	case vim.MoveRight:
		err = e.view.Move(0, 1)
	case vim.MoveWord:
		err = e.view.MoveWord(input.Motion)
	case vim.EnterInsert:
		e.view.SetMode(core.Insert)
	case vim.EnterNormal:
		e.view.SetMode(core.Normal)
	case vim.InsertText:
		err = e.view.InsertText(input.Text)
	case vim.DeleteBack:
		err = e.view.Backspace()
	case vim.DeleteWord:
		err = e.view.DeleteWord(input.Motion)
	case vim.DeleteLine:
		err = e.view.DeleteLine()
	case vim.ChangeWord:
		err = e.view.ChangeWord(input.Motion)
	case vim.ChangeLine:
		err = e.view.ChangeLine()
	case vim.Undo:
		err = e.view.Undo()
	case vim.Command:
		e.prompt = true
	}
	if err != nil {
		e.message = err.Error()
	}
	return false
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
	default:
		return 0, false
	}
}

func (e *editor) promptKey(event *tcell.EventKey) bool {
	key, ok := translateKey(event)
	if !ok {
		return false
	}
	switch key {
	case vim.Escape:
		e.prompt, e.command = false, ""
	case vim.Enter:
		command := e.command
		e.prompt, e.command = false, ""
		quit, err := e.runCommand(command)
		if err != nil {
			e.message = err.Error()
		}
		return quit
	case vim.Backspace:
		if e.command == "" {
			e.prompt = false
		} else {
			_, n := utf8.DecodeLastRuneInString(e.command)
			e.command = e.command[:len(e.command)-n]
		}
	case vim.Rune:
		e.command += string(event.Rune())
	}
	return false
}

func (e *editor) runCommand(command string) (bool, error) {
	name, arg, _ := strings.Cut(strings.TrimSpace(command), " ")
	arg = strings.TrimSpace(arg)
	switch name {
	case "":
		return false, nil
	case "e", "b":
		var id core.BufferID
		if name == "e" {
			if arg == "" {
				return false, fmt.Errorf("usage: :e <path>")
			}
			opened, err := e.session.OpenFile(arg)
			if err != nil {
				return false, err
			}
			id = opened
		} else {
			num, err := strconv.ParseUint(arg, 10, 64)
			if err != nil || num == 0 {
				return false, fmt.Errorf("usage: :b <number>")
			}
			id = core.BufferID(num)
		}
		if err := e.view.Select(id); err != nil {
			return false, err
		}
		e.top, e.left = 0, 0
		return false, nil
	case "ls", "w", "wq", "q", "q!":
		if arg != "" {
			return false, fmt.Errorf(":%s takes no arguments", name)
		}
	default:
		return false, fmt.Errorf("unknown command: %s", name)
	}

	if name == "ls" {
		e.listing = true
		return false, nil
	}
	if name == "q!" {
		return true, nil
	}
	if name == "w" || name == "wq" {
		if err := e.session.SaveFile(e.view.Active()); err != nil {
			return false, err
		}
		e.message = "Saved"
	}
	if name == "w" {
		return false, nil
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
