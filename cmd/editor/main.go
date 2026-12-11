package main

import (
	"fmt"
	"os"

	"github.com/gdamore/tcell/v2"

	"i/core"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: editor FILE [FILE ...]")
		os.Exit(2)
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "editor:", err)
		os.Exit(1)
	}
}

func run(paths []string) error {
	var session core.Session
	var first core.BufferID
	for _, path := range paths {
		id, err := session.OpenFile(path)
		if err != nil {
			return err
		}
		if first == 0 {
			first = id
		}
	}
	view := core.NewView(&session)
	if err := view.Select(first); err != nil {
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
	tui := editor{screen: screen, session: &session, view: view}
	for {
		if !tui.pasting {
			tui.draw()
		}
		switch event := screen.PollEvent().(type) {
		case *tcell.EventResize:
			screen.Sync()
		case *tcell.EventPaste:
			tui.pasteEvent(event)
		case *tcell.EventKey:
			if tui.key(event) {
				return nil
			}
		case nil:
			return nil
		}
	}
}
