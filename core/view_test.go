package core_test

import (
	"errors"
	"strings"
	"testing"

	"i/core"
)

func TestSplitInsideIndentation(t *testing.T) {
	session, view, id := viewWithText(t, "\t  one")
	if err := view.MoveMotion(core.ToRight, 1); err != nil {
		t.Fatal(err)
	}
	view.StartInsert()
	if err := view.InsertNewline(); err != nil {
		t.Fatal(err)
	}
	assertSessionText(t, session, id, "\t\n\t  one")
	if got := view.Cursor(); got != (core.Position{Line: 1, Byte: 1}) {
		t.Fatalf("cursor = %+v; want it after the copied tab", got)
	}
}

func TestInsertTextKeepsLiteralNewlines(t *testing.T) {
	session, view, id := viewWithText(t, "\t  one")
	if err := view.StartAppend(true); err != nil {
		t.Fatal(err)
	}
	if err := view.InsertText("\n two\nthree"); err != nil {
		t.Fatal(err)
	}
	assertSessionText(t, session, id, "\t  one\n two\nthree")
}

func TestDeleteWordAtLineBreak(t *testing.T) {
	for _, tc := range []struct{ name, before, after string }{
		{"keep the current line break", "word  \nnext\n", "\nnext\n"},
		{"delete a blank line", "\n  next\n", "  next\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session, view, id := viewWithText(t, tc.before)
			if err := view.Operate(core.Delete, core.WordStart, 1); err != nil {
				t.Fatal(err)
			}
			assertSessionText(t, session, id, tc.after)
			if err := view.Undo(); err != nil {
				t.Fatal(err)
			}
			assertSessionText(t, session, id, tc.before)
		})
	}
}

func TestChangeWordTypingIsOneUndoStep(t *testing.T) {
	const original = "old word\nnext\n"
	const changed = "new!\nline word\nnext\n"
	session, view, id := viewWithText(t, original)
	if err := view.Operate(core.Change, core.WordStart, 1); err != nil {
		t.Fatal(err)
	}
	if view.Mode() != core.Insert {
		t.Fatalf("mode after cw = %v; want Insert", view.Mode())
	}
	for _, text := range []string{"new", "?"} {
		if err := view.InsertText(text); err != nil {
			t.Fatal(err)
		}
	}
	if err := view.Backspace(); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"!", "\n", "line"} {
		if err := view.InsertText(text); err != nil {
			t.Fatal(err)
		}
	}
	view.EndInsert()
	assertSessionText(t, session, id, changed)

	if err := view.Undo(); err != nil {
		t.Fatal(err)
	}
	assertSessionText(t, session, id, original)
	if err := view.Undo(); !errors.Is(err, core.ErrNothingToUndo) {
		t.Fatalf("second undo = %v; want ErrNothingToUndo", err)
	}
	if err := view.Redo(); err != nil {
		t.Fatal(err)
	}
	assertSessionText(t, session, id, changed)
	if err := view.Redo(); !errors.Is(err, core.ErrNothingToRedo) {
		t.Fatalf("second redo = %v; want ErrNothingToRedo", err)
	}
}

func TestYankVisualLinesAndPaste(t *testing.T) {
	const original = "one\ntwo\nthree"
	const pasted = "one\ntwo\nthree\none\ntwo"
	session, view, id := viewWithText(t, original)
	before, err := session.BufferInfo(id)
	if err != nil {
		t.Fatal(err)
	}

	view.ToggleVisual(true)
	if err := view.MoveMotion(core.ToDown, 1); err != nil {
		t.Fatal(err)
	}
	if err := view.Operate(core.Yank, core.WholeLine, 1); err != nil {
		t.Fatal(err)
	}
	if view.Mode() != core.Normal {
		t.Fatalf("mode after yank = %v; want Normal", view.Mode())
	}
	if rev := assertSessionText(t, session, id, original); rev != before.Revision {
		t.Fatalf("yank changed the revision: %d → %d", before.Revision, rev)
	}
	if err := view.MoveMotion(core.ToDown, 2); err != nil {
		t.Fatal(err)
	}
	if err := view.Paste(false, 1); err != nil {
		t.Fatal(err)
	}
	assertSessionText(t, session, id, pasted)
	if err := view.Undo(); err != nil {
		t.Fatal(err)
	}
	assertSessionText(t, session, id, original)
}

func TestUndoIsPerBufferAndDoesNotReviveStaleRevisions(t *testing.T) {
	session, view, first := viewWithText(t, "first\n")
	second, err := session.AddBuffer("second\n")
	if err != nil {
		t.Fatal(err)
	}
	firstRead := assertSessionText(t, session, first, "first\n")
	secondRead := assertSessionText(t, session, second, "second\n")
	p := core.Position{}
	firstEdit, err := session.Replace(first, firstRead, p, p, "new ")
	if err != nil {
		t.Fatal(err)
	}
	secondEdit, err := session.Replace(second, secondRead, p, p, "new ")
	if err != nil {
		t.Fatal(err)
	}
	if err := view.Undo(); err != nil {
		t.Fatal(err)
	}
	if rev := assertSessionText(t, session, first, "first\n"); rev <= firstEdit {
		t.Fatalf("revision after undo = %d; want greater than %d", rev, firstEdit)
	}
	if rev := assertSessionText(t, session, second, "new second\n"); rev != secondEdit {
		t.Fatalf("undo affected the second buffer's revision: %d → %d", secondEdit, rev)
	}
	for _, stale := range []core.Revision{firstRead, firstEdit} {
		if _, err := session.Replace(first, stale, p, p, "stale "); !errors.Is(err, core.ErrStaleRevision) {
			t.Fatalf("edit against revision %d = %v; want ErrStaleRevision", stale, err)
		}
	}
	assertSessionText(t, session, first, "first\n")
}

func viewWithText(t *testing.T, text string) (*core.Session, *core.View, core.BufferID) {
	t.Helper()
	session := new(core.Session)
	id, err := session.AddBuffer(text)
	if err != nil {
		t.Fatal(err)
	}
	view := core.NewView(session)
	if err := view.Select(id); err != nil {
		t.Fatal(err)
	}
	return session, view, id
}

func assertSessionText(t *testing.T, session *core.Session, id core.BufferID, want string) core.Revision {
	t.Helper()
	info, err := session.BufferInfo(id)
	if err != nil {
		t.Fatal(err)
	}
	lines, revision, err := session.ReadLines(id, 0, info.LineCount)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(lines, "\n"); got != want {
		t.Fatalf("buffer %d = %q; want %q", id, got, want)
	}
	return revision
}
