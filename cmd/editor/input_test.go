package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"i/core"
)

func TestAppendAndDeleteKeys(t *testing.T) {
	for _, tc := range []struct {
		name, before, keys, after string
		cursor                    core.Position
	}{
		{"append after a Unicode character", "猫尾", "aXY\x1b", "猫XY尾", core.Position{Byte: 4}},
		{"append at end of line", "猫尾\nnext", "AXY\x1b", "猫尾XY\nnext", core.Position{Byte: 7}},
		{"append on an empty line", "\nnext", "aXY\x1b", "XY\nnext", core.Position{Byte: 1}},
		{"delete a Unicode character", "猫尾", "x", "尾", core.Position{}},
		{"counted delete", "猫尾xend", "3x", "end", core.Position{}},
		{"delete stops at line break", "猫尾x\nnext", "l3x", "猫\nnext", core.Position{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _ := editorWithScreen(t, tc.before, 20, 4)
			for _, r := range tc.keys {
				key := tcell.KeyRune
				if r == '\x1b' {
					key = tcell.KeyEsc
				}
				e.key(tcell.NewEventKey(key, r, tcell.ModNone))
				if e.message != "" {
					t.Fatalf("key %q: %s", r, e.message)
				}
			}
			assertBufferText(t, e, tc.after)
			if mode, cursor := e.view.Mode(), e.view.Cursor(); mode != core.Normal || cursor != tc.cursor {
				t.Fatalf("mode = %v, cursor = %+v; want Normal, %+v", mode, cursor, tc.cursor)
			}

			e.key(tcell.NewEventKey(tcell.KeyRune, 'u', tcell.ModNone))
			assertBufferText(t, e, tc.before)
		})
	}
}

func TestDeleteKeyOnEmptyLine(t *testing.T) {
	e, _ := editorWithScreen(t, "\nnext", 20, 4)
	id := e.view.Active()
	before, err := e.session.BufferInfo(id)
	if err != nil {
		t.Fatal(err)
	}
	e.key(tcell.NewEventKey(tcell.KeyRune, 'x', tcell.ModNone))
	after, err := e.session.BufferInfo(id)
	if err != nil {
		t.Fatal(err)
	}
	if before != after || e.message != "" {
		t.Fatalf("x on empty line: buffer info changed from %+v to %+v; message = %q", before, after, e.message)
	}
}

func TestEditNewFile(t *testing.T) {
	e, _ := editorWithScreen(t, "original", 20, 4)
	path := filepath.Join(t.TempDir(), "new file.go")
	if quit, err := e.runCommand("e " + path); quit || err != nil {
		t.Fatalf(":e = quit %v, error %v; want to open a buffer", quit, err)
	}
	assertBufferText(t, e, "")
	if quit, err := e.runCommand("q"); !quit || err != nil {
		t.Fatalf(":q with untouched buffer = quit %v, error %v; want clean exit", quit, err)
	}
	e.view.StartInsert()
	const text = "package main\n"
	if err := e.view.InsertText(text); err != nil {
		t.Fatal(err)
	}
	e.view.EndInsert()
	if quit, err := e.runCommand("q"); quit || err == nil || !strings.Contains(err.Error(), "new file.go") {
		t.Fatalf(":q with edits = quit %v, error %v; want unsaved buffer error", quit, err)
	}
	if quit, err := e.runCommand("wq"); !quit || err != nil {
		t.Fatalf(":wq = quit %v, error %v; want to save and exit", quit, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != text {
		t.Fatalf("new file = %q, error %v; want %q", data, err, text)
	}
}

func assertBufferText(t *testing.T, e *editor, want string) {
	t.Helper()
	id := e.view.Active()
	info, err := e.session.BufferInfo(id)
	if err != nil {
		t.Fatal(err)
	}
	lines, _, err := e.session.ReadLines(id, 0, info.LineCount)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(lines, "\n"); got != want {
		t.Fatalf("buffer = %q; want %q", got, want)
	}
}
