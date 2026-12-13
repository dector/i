package editor

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"i/core"
)

type countingScreen struct {
	tcell.Screen
	writes [][2]int
	fills  int
}

func (s *countingScreen) Put(x, y int, str string, style tcell.Style) (string, int) {
	s.writes = append(s.writes, [2]int{x, y})
	return s.Screen.Put(x, y, str, style)
}

func (s *countingScreen) SetContent(x, y int, r rune, combining []rune, style tcell.Style) {
	s.writes = append(s.writes, [2]int{x, y})
	s.Screen.SetContent(x, y, r, combining, style)
}

func (s *countingScreen) Fill(r rune, style tcell.Style) {
	s.fills++
	s.Screen.Fill(r, style)
}

func TestCursorMotionDoesNotRewriteVisibleText(t *testing.T) {
	e, screen := editorWithScreen(t, "package editor\n\nfunc example() {}", 80, 5)
	counted := &countingScreen{Screen: screen}
	e.screen = counted
	e.Draw()
	screen.Show()
	counted.writes = nil
	e.Draw()
	if len(counted.writes) != 0 {
		t.Fatalf("unchanged frame wrote %d cells", len(counted.writes))
	}

	e.HandleEvent(tcell.NewEventKey(tcell.KeyRune, 'j', tcell.ModNone))
	e.Draw()
	if counted.fills != 0 {
		t.Fatalf("drawing cleared the screen %d times", counted.fills)
	}
	if len(counted.writes) == 0 {
		t.Fatal("moving down should update the gutter and status")
	}
	for _, pos := range counted.writes {
		if pos[1] < 4 && pos[0] != 0 {
			t.Errorf("cursor movement rewrote buffer cell %v", pos)
		}
	}
	assertScreenCursor(t, screen, 2, 1)

	// If the host paints between draws, compare against what is on screen.
	screen.Put(2, 0, "X", textStyle)
	e.Draw()
	if got := screenText(screen, 0, 9); got != "1 package" {
		t.Fatalf("row after host draw = %q; want restored text", got)
	}
}

func TestRedrawAfterWideGlyphDeletion(t *testing.T) {
	e, screen := editorWithScreen(t, "界x", 32, 3)
	e.Draw()
	screen.Show()
	if r, _, _, width := screen.GetContent(2, 0); r != '界' || width != 2 {
		t.Fatalf("initial glyph = %q, width %d; want 界, width 2", r, width)
	}
	e.HandleEvent(tcell.NewEventKey(tcell.KeyRune, 'x', tcell.ModNone))
	e.Draw()
	screen.Show()
	if got := screenText(screen, 0, 5); got != "1 x  " {
		t.Fatalf("row after deleting wide glyph = %q; want no stale cells", got)
	}
}

func TestLineNumberGutter(t *testing.T) {
	e, screen := editorWithScreen(t, strings.Repeat("text\n", 10), 32, 5)
	e.Draw()
	if got := screenText(screen, 0, 7); got != " 1 text" {
		t.Fatalf("first row = %q; want right-aligned line 1", got)
	}
	assertScreenCursor(t, screen, 3, 0)

	for _, r := range "10G" {
		e.key(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
	e.Draw()
	if got := screenText(screen, 0, 7); got != " 7 text" {
		t.Fatalf("first row after scrolling = %q; want line 7", got)
	}
	if got := screenText(screen, 3, 7); got != "10 text" {
		t.Fatalf("last row after scrolling = %q; want line 10", got)
	}
	if got := screenText(screen, 4, 32); !strings.Contains(got, "10:1") {
		t.Fatalf("status = %q; want column 1 regardless of gutter width", got)
	}
	assertScreenCursor(t, screen, 3, 3)

	// A final newline leaves an editable buffer row, not a numbered file line.
	if err := e.view.MoveMotion(core.ToDown, 1); err != nil {
		t.Fatal(err)
	}
	e.Draw()
	if got := screenText(screen, 3, 3); got != "   " {
		t.Fatalf("gutter after final newline = %q; want blank", got)
	}

	e.key(tcell.NewEventKey(tcell.KeyRune, ':', tcell.ModNone))
	e.Draw()
	if got := screenText(screen, 4, 1); got != ":" {
		t.Fatalf("prompt = %q; want colon at screen column 0", got)
	}
	assertScreenCursor(t, screen, 1, 4)
}

func TestScreenPalette(t *testing.T) {
	e, screen := editorWithScreen(t, "one\ntwo", 32, 5)
	e.Draw()
	assertStyle := func(x, y int, want tcell.Style) {
		t.Helper()
		if _, _, got, _ := screen.GetContent(x, y); got != want {
			t.Errorf("cell (%d, %d) style = %v; want %v", x, y, got, want)
		}
	}
	assertStyle(0, 0, currentGutterStyle)
	assertStyle(0, 1, gutterStyle)
	assertStyle(2, 0, textStyle)
	assertStyle(31, 3, textStyle)
	assertStyle(31, 4, statusStyle)

	e.key(tcell.NewEventKey(tcell.KeyRune, ':', tcell.ModNone))
	e.Draw()
	assertStyle(0, 4, statusStyle)
	assertStyle(31, 4, statusStyle)
}

func TestStatusModeBadge(t *testing.T) {
	for _, tt := range []struct {
		key   rune
		badge string
		color int32
	}{
		{0, " NORMAL ", 0x75502f},
		{'i', " INSERT ", 0x44604b},
		{'v', " VISUAL ", 0x40566b},
		{'V', " VISUAL LINE ", 0x684a67},
	} {
		t.Run(strings.TrimSpace(tt.badge), func(t *testing.T) {
			e, screen := editorWithScreen(t, "text", 32, 2)
			if tt.key != 0 {
				e.key(tcell.NewEventKey(tcell.KeyRune, tt.key, tcell.ModNone))
			}
			e.Draw()
			if got := screenText(screen, 1, len(tt.badge)+2); got != tt.badge+" [" {
				t.Fatalf("status prefix = %q; want %q", got, tt.badge+" [")
			}
			wantBadge := statusStyle.Background(tcell.NewHexColor(tt.color))
			for x := 0; x < 32; x++ {
				want := statusStyle
				if x < len(tt.badge) {
					want = wantBadge
				}
				if _, _, got, _ := screen.GetContent(x, 1); got != want {
					t.Errorf("status cell %d style = %v; want %v", x, got, want)
				}
			}
		})
	}
}

func TestUnsavedStatus(t *testing.T) {
	const width = 72
	const name = "long-filename-that-does-not-fit.txt"
	e, screen := editorWithScreen(t, "", width, 3)
	path := filepath.Join(t.TempDir(), name)
	if quit, err := e.runCommand("e " + path); quit || err != nil {
		t.Fatalf(":e = quit %v, error %v; want to open a buffer", quit, err)
	}
	press := func(r rune) { e.HandleEvent(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone)) }
	status := func() string {
		e.Draw()
		return screenText(screen, 2, width)
	}
	press('i')
	press('x')
	got := status()
	if !strings.Contains(got, name+"*") {
		t.Fatalf("edited status = %q; want asterisk after filename", got)
	}
	if _, _, style, _ := screen.GetContent(strings.IndexByte(got, '*'), 2); style != statusStyle.Foreground(unsavedColor).Bold(true) {
		t.Errorf("asterisk style = %v; want bold orange", style)
	}
	press('\x1b')
	press(':')
	if got := status(); !strings.HasPrefix(got, ":") || !strings.HasSuffix(got, "*") {
		t.Fatalf("prompt status = %q; want both prompt and asterisk", got)
	}
	press('\x1b')

	screen.SetSize(32, 3)
	e.Draw()
	if got := screenText(screen, 2, 32); !strings.Contains(got, "*long-filename") {
		t.Fatalf("narrow status = %q; want asterisk before filename", got)
	}
	screen.SetSize(8, 3)
	e.Draw()
	if got := screenText(screen, 2, 8); got != "*long-fi" {
		t.Fatalf("very narrow status = %q; want asterisk and filename to take priority", got)
	}
	screen.SetSize(width, 3)
	e.HandleEvent(tcell.NewEventKey(tcell.KeyCtrlS, 0, tcell.ModCtrl))
	if got := status(); strings.TrimSpace(got) != "Saved" {
		t.Fatalf("status after save = %q; want Saved with no unsaved indicator", got)
	}
	press('x')
	if got := status(); !strings.Contains(got, name+"*") {
		t.Fatalf("status after deleting = %q; want asterisk after filename", got)
	}
	press('u')
	if got := status(); strings.Contains(got, "*") {
		t.Fatalf("status after undo to saved state = %q; want no unsaved indicator", got)
	}
}

func TestGutterStaysFixedDuringHorizontalScroll(t *testing.T) {
	e, screen := editorWithScreen(t, "a\t界bcdef", 8, 2)
	if err := e.view.MoveMotion(core.ToRight, 5); err != nil {
		t.Fatal(err)
	}
	e.view.ToggleVisual(false)
	e.Draw()
	if got := screenText(screen, 0, 2); got != "1 " {
		t.Fatalf("gutter after horizontal scroll = %q; want line 1", got)
	}
	if r, _, _, width := screen.GetContent(3, 0); r != '界' || width != 2 {
		t.Fatalf("wide glyph after tab and scroll = %q (width %d); want 界 (width 2)", r, width)
	}
	assertScreenCursor(t, screen, 7, 0)
	r, _, style, _ := screen.GetContent(7, 0)
	if r != 'd' || style != textStyle.Background(selectionColor) {
		t.Fatalf("cell at cursor = %q (style %v); want selected d", r, style)
	}

	screen.SetSize(2, 2)
	e.Draw()
	if got := screenText(screen, 0, 2); got != "cd" {
		t.Fatalf("narrow row = %q; want text without gutter", got)
	}
	assertScreenCursor(t, screen, 1, 0)
}

func editorWithScreen(t *testing.T, text string, width, height int) (*Editor, tcell.SimulationScreen) {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	screen.SetSize(width, height)

	session := new(core.Session)
	id, err := session.AddBuffer(text)
	if err != nil {
		t.Fatal(err)
	}
	view := core.NewView(session)
	if err := view.Select(id); err != nil {
		t.Fatal(err)
	}
	e := New(screen, view)
	t.Cleanup(e.Close)
	return e, screen
}

func screenText(screen tcell.Screen, y, width int) string {
	var text strings.Builder
	for x := 0; x < width; x++ {
		r, _, _, _ := screen.GetContent(x, y)
		text.WriteRune(r)
	}
	return text.String()
}

func assertScreenCursor(t *testing.T, screen tcell.SimulationScreen, wantX, wantY int) {
	t.Helper()
	if x, y, visible := screen.GetCursor(); !visible || x != wantX || y != wantY {
		t.Fatalf("cursor = (%d, %d), visible = %v; want (%d, %d), visible", x, y, visible, wantX, wantY)
	}
}
