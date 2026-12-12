package vim

import (
	"testing"

	"i/core"
)

func TestNewMotions(t *testing.T) {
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
		{"dG", core.Normal, Input{Action: Operate, Operator: core.Delete, Motion: core.ToLastLine, Count: 1}},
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

func TestCancelPendingJump(t *testing.T) {
	for _, cancel := range []Key{Escape, Rune} {
		var p Parser
		for _, r := range "2dg" {
			p.Feed(core.Normal, Rune, r)
		}
		p.Feed(core.Normal, cancel, '?')
		want := Input{Action: Move, Motion: core.ToLastLine, Count: 1}
		if got := p.Feed(core.Normal, Rune, 'G'); got != want {
			t.Fatalf("G after cancel: got %+v; want %+v", got, want)
		}
	}
}
