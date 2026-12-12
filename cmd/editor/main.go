package main

import (
	"fmt"
	"os"

	"i/core"
	"i/editor"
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
	return editor.Run(view)
}
