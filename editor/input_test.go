package editor

import (
	"fmt"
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

func TestShiftJKJump(t *testing.T) {
	e, _ := editorWithScreen(t, strings.Repeat("text\n", 7)+"last", 20, 4)
	for _, tc := range []struct {
		key  rune
		mod  tcell.ModMask
		line int
	}{
		{'j', tcell.ModNone, 1},
		{'J', tcell.ModShift, 6},
		{'J', tcell.ModNone, 7},
		{'K', tcell.ModShift, 2},
		{'K', tcell.ModNone, 0},
		{'k', tcell.ModNone, 0},
	} {
		e.key(tcell.NewEventKey(tcell.KeyRune, tc.key, tc.mod))
		if got := e.view.Cursor().Line; got != tc.line {
			t.Errorf("key %q (mod %v): line = %d; want %d", tc.key, tc.mod, got, tc.line)
		}
	}
}

func TestEnterSequencesAutoIndent(t *testing.T) {
	for _, tc := range []struct {
		name, sequence string
		mod            tcell.ModMask
	}{
		{"Enter", "\r", tcell.ModNone},
		{"Herdr Shift+Enter", "\x1b[27;2;13~", tcell.ModShift},
		{"Kitty Shift+Enter", "\x1b[13;2u", tcell.ModShift},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TERM", "xterm-256color")
			// Use the same raw input decoder as the live terminal backend.
			events := make(chan tcell.Event, 32)
			tcell.NewInputProcessor(events).ScanUTF8([]byte(tc.sequence))
			if got := len(events); got != 1 {
				t.Fatalf("decoder produced %d events; want one Enter event", got)
			}
			event := <-events
			enter, ok := event.(*tcell.EventKey)
			if !ok || enter.Key() != tcell.KeyEnter || enter.Modifiers() != tc.mod {
				t.Fatalf("decoder produced %v; want Enter with modifiers %v", event, tc.mod)
			}

			const before = "\t  one"
			e, _ := editorWithScreen(t, before, 20, 4)
			e.key(tcell.NewEventKey(tcell.KeyRune, 'A', tcell.ModNone))
			e.key(tcell.NewEventKey(tcell.KeyRune, ':', tcell.ModNone))
			e.key(enter)
			if got := e.view.Cursor(); got != (core.Position{Line: 1, Byte: 3}) {
				t.Fatalf("cursor = %+v; want it after the copied indentation", got)
			}
			e.key(tcell.NewEventKey(tcell.KeyRune, 'x', tcell.ModNone))
			e.key(tcell.NewEventKey(tcell.KeyEsc, 0, tcell.ModNone))
			assertBufferText(t, e, "\t  one:\n\t  x")
			e.key(tcell.NewEventKey(tcell.KeyRune, 'u', tcell.ModNone))
			assertBufferText(t, e, before)
		})
	}
}

func TestOpenLineAutoIndent(t *testing.T) {
	const before = "\t  one\nnext"
	for _, tc := range []struct {
		key   rune
		line  int
		after string
	}{
		{'o', 1, "\t  one\n\t  x\nnext"},
		{'O', 0, "\t  x\n\t  one\nnext"},
	} {
		t.Run(string(tc.key), func(t *testing.T) {
			e, _ := editorWithScreen(t, before, 20, 4)
			e.key(tcell.NewEventKey(tcell.KeyRune, tc.key, tcell.ModNone))
			if got := e.view.Cursor(); got != (core.Position{Line: tc.line, Byte: 3}) {
				t.Fatalf("cursor = %+v; want it after the copied indentation", got)
			}
			e.key(tcell.NewEventKey(tcell.KeyRune, 'x', tcell.ModNone))
			e.key(tcell.NewEventKey(tcell.KeyEsc, 0, tcell.ModNone))
			assertBufferText(t, e, tc.after)
			e.key(tcell.NewEventKey(tcell.KeyRune, 'u', tcell.ModNone))
			assertBufferText(t, e, before)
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

func TestCtrlSSavesAndReportsExternalChanges(t *testing.T) {
	const width = 100
	e, screen := editorWithScreen(t, "", width, 4)
	dir := t.TempDir()
	path := filepath.Join(dir, "README.md")
	for name, text := range map[string]string{"README.md": "initial", "README-1.md": "older copy"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if quit, err := e.runCommand("e " + path); quit || err != nil {
		t.Fatalf(":e = quit %v, error %v; want to open README.md", quit, err)
	}
	for _, r := range "A!" {
		e.HandleEvent(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}

	t.Setenv("TERM", "xterm-256color")
	events := make(chan tcell.Event, 32)
	tcell.NewInputProcessor(events).ScanUTF8([]byte("\x13"))
	if len(events) != 1 {
		t.Fatalf("decoder produced %d events; want one Ctrl+S event", len(events))
	}
	ctrlS := <-events
	if quit := e.HandleEvent(ctrlS); quit || e.message != "Saved" || e.view.Mode() != core.Insert {
		t.Fatalf("Ctrl+S = quit %v, message %q, mode %v; want save in Insert mode", quit, e.message, e.view.Mode())
	}
	checkFile := func(name, want string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(data) != want {
			t.Fatalf("%s = %q, error %v; want %q", name, data, err, want)
		}
	}
	checkFile("README.md", "initial!")

	e.HandleEvent(tcell.NewEventKey(tcell.KeyRune, '?', tcell.ModNone))
	e.HandleEvent(tcell.NewEventKey(tcell.KeyEsc, 0, tcell.ModNone))
	if err := os.WriteFile(path, []byte("external"), 0o600); err != nil {
		t.Fatal(err)
	}
	if e.HandleEvent(ctrlS) {
		t.Fatal("Ctrl+S requested quit after a conflict")
	}
	e.Draw()
	if status := screenText(screen, 3, width); !strings.Contains(status, "file changed on disk; not saved; use :w+") || !strings.HasSuffix(status, "*") {
		t.Fatalf("status = %q; want a conflict message suggesting :w+ and an unsaved asterisk", status)
	}
	checkFile("README.md", "external")

	for _, r := range ":w+" {
		e.HandleEvent(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
	if quit := e.HandleEvent(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone)); quit || e.message != "Saved copy: README-2.md" {
		t.Fatalf(":w+ = quit %v, message %q; want copy confirmation", quit, e.message)
	}
	checkFile("README.md", "external")
	checkFile("README-1.md", "older copy")
	checkFile("README-2.md", "initial!?")
	assertBufferText(t, e, "initial!?")
	e.Draw()
	if status := screenText(screen, 3, width); !strings.HasSuffix(status, "*") {
		t.Fatalf("status after saving a copy = %q; want unsaved asterisk for the original buffer", status)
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

func TestSwitchBufferByName(t *testing.T) {
	e, _ := editorWithScreen(t, "original", 80, 5)
	original := e.view.Active()
	id, err := e.session.OpenFile(filepath.Join(t.TempDir(), "notes draft.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if quit, err := e.runCommand("b notes draft.txt"); quit || err != nil || e.view.Active() != id {
		t.Fatalf("switch by name = quit %v, error %v, active %d; want buffer %d", quit, err, e.view.Active(), id)
	}
	if quit, err := e.runCommand("b notes"); quit || err == nil || e.view.Active() != id {
		t.Fatalf("partial name = quit %v, error %v, active %d; want no match and buffer %d unchanged", quit, err, e.view.Active(), id)
	}
	if quit, err := e.runCommand(fmt.Sprintf("b %d", original)); quit || err != nil || e.view.Active() != original {
		t.Fatalf("switch by number = quit %v, error %v, active %d; want buffer %d", quit, err, e.view.Active(), original)
	}
}

func TestSwitchBufferByAmbiguousName(t *testing.T) {
	const width = 240
	e, screen := editorWithScreen(t, "original", width, 5)
	original := e.view.Active()
	var ids []core.BufferID
	for range 2 {
		id, err := e.session.OpenFile(filepath.Join(t.TempDir(), "main.go"))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	for _, r := range ":b main.go" {
		e.key(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
	e.key(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
	if e.view.Active() != original {
		t.Fatal("an ambiguous name switched buffers")
	}
	e.Draw()
	if got := screenText(screen, 4, width); !strings.Contains(got, "ambiguous buffer name") {
		t.Fatalf("status = %q; want an ambiguity message", strings.TrimSpace(got))
	}
	matches := e.session.Buffers()[1:]
	for row, id := range ids {
		want := fmt.Sprintf("%d %s", id, matches[row].Path)
		if got := strings.TrimSpace(screenText(screen, row, width)); got != want {
			t.Errorf("match %d = %q; want %q", row, got, want)
		}
	}
	e.key(tcell.NewEventKey(tcell.KeyEsc, 0, tcell.ModNone))
	if e.listing != nil {
		t.Fatal("Esc did not dismiss the match list")
	}
}

func assertBufferText(t *testing.T, e *Editor, want string) {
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
