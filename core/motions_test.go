package core_test

import (
	"strings"
	"testing"

	"i/core"
)

func TestLineJump(t *testing.T) {
	text := "  first\n" + strings.Repeat("second\n", 40) + "\t42\n\t last\n"
	for _, tc := range []struct {
		name   string
		motion core.Motion
		count  int
		want   core.Position
	}{
		{"gg", core.ToLineNumber, 1, core.Position{Byte: 2}},
		{"G", core.ToLastLine, 1, core.Position{Line: 42, Byte: 2}},
		{"42G", core.ToLineNumber, 42, core.Position{Line: 41, Byte: 1}},
		{"past EOF", core.ToLineNumber, 999, core.Position{Line: 42, Byte: 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, view, _ := viewWithText(t, text)
			checkMotion(t, view, core.ToDown, 5, core.Position{Line: 5})
			checkMotion(t, view, tc.motion, tc.count, tc.want)
		})
	}
	_, view, _ := viewWithText(t, "")
	checkMotion(t, view, core.ToLastLine, 1, core.Position{})
}

func TestBackwardWordMotions(t *testing.T) {
	for _, tc := range []struct {
		name   string
		motion core.Motion
		count  int
		line   int
		steps  int
		want   core.Position
	}{
		{"inside a Unicode word", core.PrevWordStart, 1, 0, 5, core.Position{Byte: 6}},
		{"before punctuation", core.PrevWordStart, 1, 0, 4, core.Position{Byte: 5}},
		{"big word with punctuation", core.PrevBigWordStart, 1, 0, 4, core.Position{Byte: 2}},
		{"counted big words", core.PrevBigWordStart, 2, 2, 4, core.Position{Byte: 2}},
		{"empty line is a stop", core.PrevWordStart, 1, 2, 4, core.Position{Line: 1}},
		{"count across lines", core.PrevWordStart, 3, 2, 4, core.Position{Byte: 5}},
		{"start of buffer", core.PrevWordStart, 10, 0, 4, core.Position{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, view, _ := viewWithText(t, "  猫.a猫  \n\n    next")
			if tc.line > 0 {
				if err := view.MoveMotion(core.ToDown, tc.line); err != nil {
					t.Fatal(err)
				}
			}
			if err := view.MoveMotion(core.ToRight, tc.steps); err != nil {
				t.Fatal(err)
			}
			checkMotion(t, view, tc.motion, tc.count, tc.want)
		})
	}
}

func TestOperatorsWithNewMotions(t *testing.T) {
	session, view, id := viewWithText(t, "foo.bar baz\nnext\nlast\n")
	checkMotion(t, view, core.ToRight, 4, core.Position{Byte: 4})
	if err := view.Operate(core.Delete, core.PrevBigWordStart, 1); err != nil {
		t.Fatal(err)
	}
	assertSessionText(t, session, id, "bar baz\nnext\nlast\n")
	checkMotion(t, view, core.ToDown, 1, core.Position{Line: 1})
	if err := view.Operate(core.Delete, core.ToLastLine, 1); err != nil {
		t.Fatal(err)
	}
	assertSessionText(t, session, id, "bar baz\n")
}

func checkMotion(t *testing.T, view *core.View, motion core.Motion, count int, want core.Position) {
	t.Helper()
	if err := view.MoveMotion(motion, count); err != nil {
		t.Fatal(err)
	}
	if got := view.Cursor(); got != want {
		t.Fatalf("cursor = %+v; want %+v", got, want)
	}
}
