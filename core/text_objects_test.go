package core_test

import (
	"errors"
	"testing"

	"i/core"
)

func TestDeletePairedTextObject(t *testing.T) {
	const nested = "pre (\n  (猫) \")\"\n) post"
	for _, tc := range []struct {
		name, before, after string
		cursor              core.Position
		object              core.TextObject
		count               int
	}{
		{
			name:   "inner quote skips an escaped quote after UTF-8",
			before: `é "猫\"犬" "後"`,
			after:  `é "" "後"`,
			cursor: core.Position{Byte: len(`é "猫\"`)},
			object: core.TextObject{Delimiter: '"'},
			count:  1,
		},
		{
			name:   "closing delimiter selects the inner pair",
			before: nested,
			after:  "pre (\n  () \")\"\n) post",
			cursor: core.Position{Line: 1, Byte: len("  (猫")},
			object: core.TextObject{Delimiter: ')'},
			count:  1,
		},
		{
			name:   "count selects the multiline outer pair and keeps adjacent spaces",
			before: nested,
			after:  "pre  post",
			cursor: core.Position{Line: 1, Byte: len("  (猫")},
			object: core.TextObject{Delimiter: ')', Around: true},
			count:  2,
		},
		{
			name:   "braces ignore later sibling pairs",
			before: "{{a}{b}}",
			after:  "{}",
			cursor: core.Position{Byte: 2},
			object: core.TextObject{Delimiter: '}'},
			count:  2,
		},
		{
			name:   "angle brackets",
			before: "a <x> b",
			after:  "a  b",
			cursor: core.Position{Byte: 3},
			object: core.TextObject{Delimiter: '>', Around: true},
			count:  1,
		},
		{
			name:   "single quotes",
			before: "a 'x' b",
			after:  "a '' b",
			cursor: core.Position{Byte: 3},
			object: core.TextObject{Delimiter: '\''},
			count:  1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session, view, id := viewWithText(t, tc.before)
			if err := view.MoveTo(tc.cursor); err != nil {
				t.Fatal(err)
			}
			if err := view.OperateTextObject(core.Delete, tc.object, tc.count); err != nil {
				t.Fatal(err)
			}
			assertSessionText(t, session, id, tc.after)
		})
	}
}

func TestChangePairedTextObjectWithoutMatchIsNoOp(t *testing.T) {
	const original = "pre 'open\nclose'"
	session, view, id := viewWithText(t, original)
	pos := core.Position{Byte: len("pre ")}
	if err := view.MoveTo(pos); err != nil {
		t.Fatal(err)
	}
	before := assertSessionText(t, session, id, original)
	if err := view.OperateTextObject(core.Change, core.TextObject{Delimiter: '\''}, 1); err != nil {
		t.Fatal(err)
	}
	if got := view.Mode(); got != core.Normal {
		t.Fatalf("mode = %v; want Normal", got)
	}
	if got := view.Cursor(); got != pos {
		t.Fatalf("cursor = %+v; want %+v", got, pos)
	}
	if got := assertSessionText(t, session, id, original); got != before {
		t.Fatalf("revision = %v; want %v", got, before)
	}
}

func TestChangePairedTextObjectTypingIsOneUndoStep(t *testing.T) {
	const original = "pre [old] post"
	session, view, id := viewWithText(t, original)
	if err := view.MoveTo(core.Position{Byte: len("pre ")}); err != nil {
		t.Fatal(err)
	}
	if err := view.OperateTextObject(core.Change, core.TextObject{Delimiter: '['}, 1); err != nil {
		t.Fatal(err)
	}
	if got := view.Mode(); got != core.Insert {
		t.Fatalf("mode = %v; want Insert", got)
	}
	if err := view.InsertText("new!"); err != nil {
		t.Fatal(err)
	}
	view.EndInsert()
	assertSessionText(t, session, id, "pre [new!] post")
	if err := view.Undo(); err != nil {
		t.Fatal(err)
	}
	assertSessionText(t, session, id, original)
	if err := view.Undo(); !errors.Is(err, core.ErrNothingToUndo) {
		t.Fatalf("second undo = %v; want ErrNothingToUndo", err)
	}
}

func TestYankNextPairedTextObjectAndPaste(t *testing.T) {
	const original = "pre `猫` post"
	session, view, id := viewWithText(t, original)
	before := assertSessionText(t, session, id, original)
	object := core.TextObject{Delimiter: '`', Around: true}
	if err := view.OperateTextObject(core.Yank, object, 1); err != nil {
		t.Fatal(err)
	}
	if got := assertSessionText(t, session, id, original); got != before {
		t.Fatalf("yank changed revision from %v to %v", before, got)
	}
	if err := view.MoveTo(core.Position{Byte: len("pre `猫` ")}); err != nil {
		t.Fatal(err)
	}
	if err := view.Paste(true, 1); err != nil {
		t.Fatal(err)
	}
	assertSessionText(t, session, id, "pre `猫` `猫`post")
}
