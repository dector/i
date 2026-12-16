package core_test

import (
	"errors"
	"strings"
	"testing"

	"i/core"
)

// | marks the cursor; it is not part of the buffer.
func argumentFixture(t *testing.T, marked string) (string, core.Position) {
	t.Helper()
	left, right, ok := strings.Cut(marked, "|")
	if !ok {
		t.Fatal("missing cursor marker")
	}
	return left + right, core.Position{
		Line: strings.Count(left, "\n"),
		Byte: len(left) - strings.LastIndexByte(left, '\n') - 1,
	}
}

func TestDeleteArgumentTextObject(t *testing.T) {
	for _, tc := range []struct {
		name, marked, want string
		around             bool
	}{
		{"inner keeps whitespace", "foo(  ol|d  , next)", "foo(    , next)", false},
		{"comma selects next", "foo(a|, b, c)", "foo(a, , c)", false},
		{"space after comma selects next", "foo(a, | b, c)", "foo(a,  , c)", false},
		{"innermost parens", "foo(a, bar(x, y|z), c)", "foo(a, bar(x, ), c)", false},
		{"complete inner call inside incomplete outer call", "foo(a, bar(x, y|z)", "foo(a, bar(x, )", false},
		{"nested paren commas", "foo(|x + bar(a, b), c)", "foo(, c)", false},
		{"nested bracket commas", "foo(|xs[a, b], c)", "foo(, c)", false},
		{"nested brace commas", "foo(|T{a, b}, c)", "foo(, c)", false},
		{"quoted parens and escaped quote", `foo("a\", (b, |c)", d)`, "foo(, d)", false},
		{"multiline inner", "foo(a,\n  [x,\n   |y]  , z)", "foo(a,\n    , z)", false},
		{"around first", "foo(a|bc,  def, ghi)", "foo(def, ghi)", true},
		{"around middle", "foo(abc, d|ef,  ghi)", "foo(abc, ghi)", true},
		{"around at comma selects next", "foo(a|, b, c)", "foo(a, c)", true},
		{"around last", "foo(abc, def,\t g|hi)", "foo(abc, def)", true},
		{"around multiline", "foo(\n  a|bc,\n  def,\n  ghi,\n)", "foo(\n  def,\n  ghi,\n)", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text, pos := argumentFixture(t, tc.marked)
			session, view, id := viewWithText(t, text)
			if err := view.MoveTo(pos); err != nil {
				t.Fatal(err)
			}
			object := core.TextObject{Delimiter: 'a', Around: tc.around}
			if err := view.OperateTextObject(core.Delete, object, 1); err != nil {
				t.Fatal(err)
			}
			assertSessionText(t, session, id, tc.want)
		})
	}
}

func TestChangeArgumentTextObject(t *testing.T) {
	for _, tc := range []struct {
		name, marked, after, typed string
		wantMode                   core.Mode
		wantCursor                 core.Position
	}{
		{"replace first argument", "foo(|a, b, c)", "foo(, b, c)", "foo(new, b, c)", core.Insert, core.Position{Byte: len("foo(")}},
		{"replace text", "foo(a,  ol|d  , b)", "foo(a,    , b)", "foo(a,  new  , b)", core.Insert, core.Position{Byte: len("foo(a,  ")}},
		{"explicit empty slot", "foo(|, b)", "foo(, b)", "foo(new, b)", core.Insert, core.Position{Byte: len("foo(")}},
		{"no arguments", "foo(|)", "foo()", "", core.Normal, core.Position{Byte: len("foo(")}},
		{"no slot after trailing comma", "foo(a, | )", "foo(a,  )", "", core.Normal, core.Position{Byte: len("foo(a, ")}},
		{"no enclosing parens", "pre |word foo(a)", "pre word foo(a)", "", core.Normal, core.Position{Byte: len("pre ")}},
		{"missing closing paren", "foo(a, b|c", "foo(a, bc", "", core.Normal, core.Position{Byte: len("foo(a, b")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text, pos := argumentFixture(t, tc.marked)
			session, view, id := viewWithText(t, text)
			if err := view.MoveTo(pos); err != nil {
				t.Fatal(err)
			}
			before := assertSessionText(t, session, id, text)
			if err := view.OperateTextObject(core.Change, core.TextObject{Delimiter: 'a'}, 1); err != nil {
				t.Fatal(err)
			}
			if got := view.Mode(); got != tc.wantMode {
				t.Fatalf("mode = %v; want %v", got, tc.wantMode)
			}
			if got := view.Cursor(); got != tc.wantCursor {
				t.Fatalf("cursor = %+v; want %+v", got, tc.wantCursor)
			}
			rev := assertSessionText(t, session, id, tc.after)
			if tc.wantMode == core.Normal {
				if rev != before {
					t.Fatalf("no-op changed revision from %v to %v", before, rev)
				}
				return
			}
			if err := view.InsertText("new"); err != nil {
				t.Fatal(err)
			}
			view.EndInsert()
			assertSessionText(t, session, id, tc.typed)
			if err := view.Undo(); err != nil {
				t.Fatal(err)
			}
			assertSessionText(t, session, id, text)
			if err := view.Undo(); !errors.Is(err, core.ErrNothingToUndo) {
				t.Fatalf("second undo = %v; want ErrNothingToUndo", err)
			}
		})
	}
}

func TestYankInnerArgumentAndPaste(t *testing.T) {
	text, pos := argumentFixture(t, "foo(é,  |猫  , b)\n>")
	session, view, id := viewWithText(t, text)
	if err := view.MoveTo(pos); err != nil {
		t.Fatal(err)
	}
	before := assertSessionText(t, session, id, text)
	if err := view.OperateTextObject(core.Yank, core.TextObject{Delimiter: 'a'}, 1); err != nil {
		t.Fatal(err)
	}
	if got := assertSessionText(t, session, id, text); got != before {
		t.Fatalf("yank changed revision from %v to %v", before, got)
	}
	if err := view.MoveTo(core.Position{Line: 1}); err != nil {
		t.Fatal(err)
	}
	if err := view.Paste(true, 1); err != nil {
		t.Fatal(err)
	}
	assertSessionText(t, session, id, "foo(é,  猫  , b)\n猫>")
}
