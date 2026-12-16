package vim

import (
	"testing"

	"i/core"
)

func TestCommandSequences(t *testing.T) {
	for _, tc := range []struct {
		keys string
		mode core.Mode
		want Input
	}{
		{"J", core.Normal, Input{Action: Move, Motion: core.ToDown, Count: 5}},
		{"K", core.Normal, Input{Action: Move, Motion: core.ToUp, Count: 5}},
		{"2J", core.Visual, Input{Action: Move, Motion: core.ToDown, Count: 10}},
		{"K", core.VisualLine, Input{Action: Move, Motion: core.ToUp, Count: 5}},
		{"J", core.Insert, Input{Action: InsertText, Text: "J"}},
		{"K", core.Insert, Input{Action: InsertText, Text: "K"}},
		{"dJ", core.Normal, Input{}},
		{"dK", core.Normal, Input{}},
		{"0", core.Normal, Input{Action: Move, Motion: core.ToLineStart, Count: 1}},
		{"20w", core.Normal, Input{Action: Move, Motion: core.WordStart, Count: 20}},
		{"2dw", core.Normal, Input{Action: Operate, Operator: core.Delete, Motion: core.WordStart, Count: 2}},
		{"2>>", core.Normal, Input{Action: Indent, Count: 2}},
		{"<<", core.Normal, Input{Action: Outdent, Count: 1}},
		{"><", core.Normal, Input{}},
		{">g", core.Normal, Input{}},
		{"2>", core.VisualLine, Input{Action: Indent, Count: 1}},
		{"<", core.VisualLine, Input{Action: Outdent, Count: 1}},
		{">", core.Visual, Input{}},
		{"<", core.Visual, Input{}},
		{"gg", core.Normal, Input{Action: Move, Motion: core.ToLineNumber, Count: 1}},
		{"42gg", core.Normal, Input{Action: Move, Motion: core.ToLineNumber, Count: 42}},
		{"G", core.Normal, Input{Action: Move, Motion: core.ToLastLine, Count: 1}},
		{"1G", core.Normal, Input{Action: Move, Motion: core.ToLineNumber, Count: 1}},
		{"42G", core.Normal, Input{Action: Move, Motion: core.ToLineNumber, Count: 42}},
		{"10000G", core.Normal, Input{Action: Move, Motion: core.ToLineNumber, Count: 10000}},
		{"10000b", core.Normal, Input{Action: Move, Motion: core.PrevWordStart, Count: 9999}},
		{"G", core.VisualLine, Input{Action: Move, Motion: core.ToLastLine, Count: 1}},
		{"2b", core.Normal, Input{Action: Move, Motion: core.PrevWordStart, Count: 2}},
		{"B", core.Visual, Input{Action: Move, Motion: core.PrevBigWordStart, Count: 1}},
		{"db", core.Normal, Input{Action: Operate, Operator: core.Delete, Motion: core.PrevWordStart, Count: 1}},
		{"cB", core.Normal, Input{Action: Operate, Operator: core.Change, Motion: core.PrevBigWordStart, Count: 1}},
		{"ygg", core.Normal, Input{Action: Operate, Operator: core.Yank, Motion: core.ToLineNumber, Count: 1}},
		{"42dgg", core.Normal, Input{Action: Operate, Operator: core.Delete, Motion: core.ToLineNumber, Count: 42}},
		{"dG", core.Normal, Input{Action: Operate, Operator: core.Delete, Motion: core.ToLastLine, Count: 1}},
		{`ci"`, core.Normal, Input{Action: OperateTextObject, Operator: core.Change, TextObject: core.TextObject{Delimiter: '"'}, Count: 1}},
		{"2da)", core.Normal, Input{Action: OperateTextObject, Operator: core.Delete, TextObject: core.TextObject{Delimiter: ')', Around: true}, Count: 2}},
		{"ya{", core.Normal, Input{Action: OperateTextObject, Operator: core.Yank, TextObject: core.TextObject{Delimiter: '{', Around: true}, Count: 1}},
		{"cia", core.Normal, Input{Action: OperateTextObject, Operator: core.Change, TextObject: core.TextObject{Delimiter: 'a'}, Count: 1}},
		{"daa", core.Normal, Input{Action: OperateTextObject, Operator: core.Delete, TextObject: core.TextObject{Delimiter: 'a', Around: true}, Count: 1}},
		{"yia", core.Normal, Input{Action: OperateTextObject, Operator: core.Yank, TextObject: core.TextObject{Delimiter: 'a'}, Count: 1}},
		{"cig", core.Normal, Input{}},
		{"rg", core.Normal, Input{Action: ReplaceRune, Rune: 'g', Count: 1}},
	} {
		t.Run(tc.keys, func(t *testing.T) {
			var p Parser
			for i, r := range tc.keys {
				want := Input{}
				if i == len(tc.keys)-1 {
					want = tc.want
				}
				if got := p.Feed(tc.mode, Rune, r); got != want {
					t.Fatalf("after %q: got %+v; want %+v", tc.keys[:i+1], got, want)
				}
			}
			if p != (Parser{}) {
				t.Fatalf("parser did not reset after command: %+v", p)
			}
		})
	}
}

func TestCancelPendingCommand(t *testing.T) {
	for _, prefix := range []string{"2", "2d", "2dg", "2r", "2>", "2di"} {
		t.Run(prefix, func(t *testing.T) {
			var p Parser
			for _, r := range prefix {
				p.Feed(core.Normal, Rune, r)
			}
			if got := p.Feed(core.Normal, Escape, 0); got != (Input{Action: EnterNormal}) {
				t.Fatalf("Escape: got %+v; want EnterNormal", got)
			}
			if p != (Parser{}) {
				t.Fatalf("parser did not reset after Escape: %+v", p)
			}
			want := Input{Action: Move, Motion: core.ToLastLine, Count: 1}
			if got := p.Feed(core.Normal, Rune, 'G'); got != want {
				t.Fatalf("G after Escape: got %+v; want %+v", got, want)
			}
		})
	}
}

func TestInvalidMotionSuffixClearsPendingOperator(t *testing.T) {
	var p Parser
	for _, r := range "2dg?" {
		if got := p.Feed(core.Normal, Rune, r); got != (Input{}) {
			t.Fatalf("2dg?: got unexpected input %+v at %q", got, r)
		}
	}
	want := Input{Action: Move, Motion: core.ToLastLine, Count: 1}
	if got := p.Feed(core.Normal, Rune, 'G'); got != want {
		t.Fatalf("G after invalid suffix: got %+v; want %+v", got, want)
	}
}
