package editor

import "testing"

func TestCompactRGBFrame(t *testing.T) {
	const (
		rgbReset = "\x1b(B\x1b[m\x1b[38;2;"
		fg       = "1;2;3"
		newFG    = "14;20;36"
		bg       = "7;8;9"
		newBG    = "11;12;13"
		move     = "\x1b[4;12H"
		bold     = "\x1b[1m"
		acs      = "\x1b(0"
	)
	style := func(fg, bg string) string { return rgbReset + fg + ";48;2;" + bg + "m" }
	first := style(fg, bg)
	for _, tc := range []struct{ name, input, want string }{
		{"first full style", first, first},
		{"foreground only", first + "one" + move + style(newFG, bg) + "two", first + "one" + move + "\x1b[38;2;" + newFG + "mtwo"},
		{"background only", first + "界" + style(fg, newBG), first + "界\x1b[48;2;" + newBG + "m"},
		{"unchanged style", first + "some" + first + " text", first + "some text"},
		{"both change", first + style(newFG, newBG), first + style(newFG, newBG)},
		{"bold needs reset", first + bold + "one" + move + first, first + bold + "one" + move + first},
		{"charset needs reset", first + acs + "q" + first, first + acs + "q" + first},
		{"shift out needs reset", first + "\x0e" + first, first + "\x0e" + first},
		{"other reset needs full style", first + "\x1b[0m" + first, first + "\x1b[0m" + first},
		{"unrecognized style", first + rgbReset + "4;5;6m" + first, first + rgbReset + "4;5;6m" + first},
		{"truncated sequence", first + rgbReset + "1;2", first + rgbReset + "1;2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(compactRGBFrame(nil, []byte(tc.input), []byte(rgbReset))); got != tc.want {
				t.Fatalf("output = %q; want %q", got, tc.want)
			}
		})
	}
}
