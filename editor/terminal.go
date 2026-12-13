package editor

import (
	"bytes"
	"io"
	"os"

	"github.com/gdamore/tcell/v2"
)

func newEditorScreen() (tcell.Screen, error) {
	// Keep tcell's native backend on other terminals. This optimization only
	// recognizes the RGB sequences that tcell emits for xterm-like terminals.
	ti, err := tcell.LookupTerminfo(os.Getenv("TERM"))
	if err != nil || !ti.XTermLike || os.Getenv("TCELL_TRUECOLOR") == "disable" || os.Getenv("NO_COLOR") != "" {
		return tcell.NewScreen()
	}
	// Only the known SGR/charset resets are safe to remove when nothing
	// since the preceding color change could have changed those modes.
	switch ti.AttrOff {
	case "\x1b[m", "\x1b[0m", "\x1b(B\x1b[m", "\x1b[m\x0f":
	default:
		return tcell.NewScreen()
	}
	tty, err := tcell.NewDevTty()
	if err != nil {
		return tcell.NewScreen()
	}
	screen, err := tcell.NewTerminfoScreenFromTtyTerminfo(&compactTTY{
		Tty: tty, rgbReset: []byte(ti.AttrOff + "\x1b[38;2;"),
	}, ti)
	if err != nil {
		_ = tty.Close()
	}
	return screen, err
}

// compactTTY leaves input, resize, and terminal lifecycle to tcell. It removes
// redundant RGB attributes from each buffered frame independently.
type compactTTY struct {
	tcell.Tty
	rgbReset []byte
	buf      []byte
}

func (t *compactTTY) Write(p []byte) (int, error) {
	if !bytes.HasPrefix(p, []byte("\x1b[?2026h")) || !bytes.Contains(p, t.rgbReset) {
		return t.Tty.Write(p)
	}
	t.buf = compactRGBFrame(t.buf[:0], p, t.rgbReset)
	n, err := t.Tty.Write(t.buf)
	if n != len(t.buf) && err == nil {
		err = io.ErrShortWrite
	}
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

func compactRGBFrame(dst, p, rgbReset []byte) []byte {
	var prevFG, prevBG []byte
	for {
		at := bytes.Index(p, rgbReset)
		if at < 0 {
			return append(dst, p...)
		}
		gap := p[:at]
		dst = append(dst, gap...)
		p = p[at:]
		fg, bg, rest := readRGBStyle(p[len(rgbReset):])
		if rest == nil {
			dst = append(dst, p[:len(rgbReset)]...)
			p = p[len(rgbReset):]
			prevFG, prevBG = nil, nil
			continue
		}
		sameFG, sameBG := bytes.Equal(fg, prevFG), bytes.Equal(bg, prevBG)
		switch {
		case !sameFG && !sameBG || !textAndCursorMoves(gap):
			dst = append(dst, p[:len(p)-len(rest)]...)
		case !sameFG:
			dst = append(dst, "\x1b[38;2;"...)
			dst = append(dst, fg...)
			dst = append(dst, 'm')
		case !sameBG:
			dst = append(dst, "\x1b[48;2;"...)
			dst = append(dst, bg...)
			dst = append(dst, 'm')
		}
		p, prevFG, prevBG = rest, fg, bg
	}
}

func readRGBStyle(p []byte) (fg, bg, rest []byte) {
	fg, tail, ok := readRGB(p, ';')
	if !ok || !bytes.HasPrefix(tail, []byte("48;2;")) {
		return nil, nil, nil
	}
	bg, rest, _ = readRGB(tail[len("48;2;"):], 'm')
	return fg, bg, rest
}

// readRGB accepts exactly three decimal components followed by end.
func readRGB(p []byte, end byte) (rgb, rest []byte, ok bool) {
	i := 0
	for component := range 3 {
		start := i
		for i < len(p) && p[i] >= '0' && p[i] <= '9' {
			i++
		}
		delim := byte(';')
		if component == 2 {
			delim = end
		}
		if i == start || i-start > 3 || i == len(p) || p[i] != delim {
			return nil, nil, false
		}
		i++
	}
	return p[:i-1], p[i:], true
}

// Any escape other than a cursor address might change the current attributes
// or character set. In that case retain the next full reset.
func textAndCursorMoves(p []byte) bool {
	for i := 0; i < len(p); i++ {
		if p[i] >= ' ' {
			continue
		}
		if p[i] != '\x1b' || i+1 == len(p) || p[i+1] != '[' {
			return false
		}
		i += 2
		for i < len(p) && (p[i] >= '0' && p[i] <= '9' || p[i] == ';') {
			i++
		}
		if i == len(p) || p[i] != 'H' {
			return false
		}
	}
	return true
}
