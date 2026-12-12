package main

import (
	"fmt"
	"os"

	"github.com/gdamore/tcell/v2"

	"i/core"
	"i/editor"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run . FILE")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(path string) error {
	var session core.Session
	id, err := session.OpenFile(path)
	if err != nil {
		return err
	}
	view := core.NewView(&session)
	if err := view.Select(id); err != nil {
		return err
	}

	screen, err := tcell.NewScreen()
	if err != nil {
		return err
	}
	if err := screen.Init(); err != nil {
		return err
	}
	defer screen.Fini()
	screen.EnablePaste()

	var active *editor.Editor
	defer func() {
		if active != nil {
			active.Close()
		}
	}()
	for {
		if active != nil {
			active.Draw()
		} else {
			screen.Fill(' ', tcell.StyleDefault)
			screen.HideCursor()
			screen.PutStr(0, 0, "tcell host")
			screen.PutStr(0, 2, "e: open editor   q: quit host")
		}
		screen.Show()

		event := screen.PollEvent()
		if event == nil {
			return nil
		}
		if _, ok := event.(*tcell.EventResize); ok {
			screen.Sync()
			continue
		}
		if active != nil {
			if active.HandleEvent(event) {
				active.Close()
				active = nil
			}
			continue
		}
		if key, ok := event.(*tcell.EventKey); ok && key.Key() == tcell.KeyRune {
			switch key.Rune() {
			case 'e':
				active = editor.New(screen, view)
			case 'q':
				return nil
			}
		}
	}
}
