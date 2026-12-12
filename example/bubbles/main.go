package main

import (
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"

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
	_, err = tea.NewProgram(host{view: view}).Run()
	return err
}

type host struct {
	view   *core.View
	status string
}

func (h host) Init() tea.Cmd { return nil }

func (h host) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "e":
			// Exec releases Bubble Tea's terminal, then reclaims it after Run returns.
			return h, tea.Exec(editorCommand{h.view}, func(err error) tea.Msg {
				return editorClosed{err: err}
			})
		case "q", "ctrl+c":
			return h, tea.Quit
		}
	case editorClosed:
		h.status = "Back from the editor."
		if msg.err != nil {
			h.status = "Editor: " + msg.err.Error()
		}
	}
	return h, nil
}

func (h host) View() tea.View {
	view := tea.NewView("Bubble Tea host\n\ne: open editor   q: quit host\n" + h.status)
	view.AltScreen = true
	return view
}

type editorClosed struct{ err error }

type editorCommand struct{ view *core.View }

func (c editorCommand) Run() error { return editor.Run(c.view) }

// The editor opens the terminal itself; it doesn't use Bubble Tea's streams.
func (editorCommand) SetStdin(io.Reader)  {}
func (editorCommand) SetStdout(io.Writer) {}
func (editorCommand) SetStderr(io.Writer) {}
