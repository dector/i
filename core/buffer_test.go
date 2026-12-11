package core_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"i/core"
)

func TestBufferReplace(t *testing.T) {
	tests := []struct {
		name       string
		initial    string
		start, end core.Position
		text, want string
	}{
		{
			name: "insert into empty buffer",
			text: "package main\n", want: "package main\n",
		},
		{
			name: "replace within a line", initial: "abc\ndef",
			start: core.Position{Line: 0, Byte: 1}, end: core.Position{Line: 0, Byte: 2},
			text: "XYZ", want: "aXYZc\ndef",
		},
		{
			name: "join lines", initial: "abc\ndef\nghi",
			start: core.Position{Line: 0, Byte: 3}, end: core.Position{Line: 2, Byte: 0},
			want: "abcghi",
		},
		{
			name: "replace across lines", initial: "abc\ndef\nghi",
			start: core.Position{Line: 0, Byte: 1}, end: core.Position{Line: 1, Byte: 2},
			text: "X\nY", want: "aX\nYf\nghi",
		},
		{
			name: "delete all text", initial: "abc\n",
			end: core.Position{Line: 1, Byte: 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := newBuffer(t, tt.initial)
			if err := buf.Replace(tt.start, tt.end, tt.text); err != nil {
				t.Fatal(err)
			}
			assertBufferText(t, buf, tt.want)
		})
	}
}

func TestBufferMovesAndGrowsGap(t *testing.T) {
	buf := newBuffer(t, "a\nb\nc\nd")
	extraLines := strings.Repeat("x\n", 16)
	inserts := []struct {
		at         core.Position
		text, want string
	}{
		{core.Position{Line: 1, Byte: 1}, "\n", "a\nb\n\nc\nd"},
		{core.Position{Line: 4, Byte: 1}, "\nend", "a\nb\n\nc\nd\nend"},
		{core.Position{Line: 0, Byte: 0}, "top\n", "top\na\nb\n\nc\nd\nend"},
		{core.Position{Line: 3, Byte: 0}, extraLines, "top\na\nb\n" + extraLines + "\nc\nd\nend"},
	}
	for _, insert := range inserts {
		if err := buf.Replace(insert.at, insert.at, insert.text); err != nil {
			t.Fatalf("insert at %+v: %v", insert.at, err)
		}
		assertBufferText(t, buf, insert.want)
	}

	// Read a partial range spanning the gap, then make sure editing the
	// returned slice cannot affect the underlying buffer.
	lines, err := buf.ReadLines(18, 21)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(lines, []string{"x", "", "c"}) {
		t.Fatalf("ReadLines(18, 21) = %q; want [\"x\" \"\" \"c\"]", lines)
	}
	lines[0] = "changed"
	assertBufferText(t, buf, inserts[len(inserts)-1].want)
}

func TestBufferUTF8Boundaries(t *testing.T) {
	buf := newBuffer(t, "aé🙂z")
	if err := buf.Replace(core.Position{Byte: 1}, core.Position{Byte: 3}, "界"); err != nil {
		t.Fatal(err)
	}
	assertBufferText(t, buf, "a界🙂z")

	tests := []struct {
		name       string
		start, end core.Position
		text       string
		want       error
	}{
		{"split code point", core.Position{Byte: 2}, core.Position{Byte: 4}, "", core.ErrInvalidRange},
		{"reverse range", core.Position{Byte: 4}, core.Position{Byte: 1}, "", core.ErrInvalidRange},
		{"past end of line", core.Position{}, core.Position{Byte: 10}, "", core.ErrInvalidRange},
		{"nonexistent line", core.Position{}, core.Position{Line: 1}, "", core.ErrInvalidRange},
		{"invalid UTF-8", core.Position{}, core.Position{}, "\xff", core.ErrInvalidUTF8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := buf.Replace(tt.start, tt.end, tt.text); !errors.Is(err, tt.want) {
				t.Fatalf("Replace error = %v; want %v", err, tt.want)
			}
			assertBufferText(t, buf, "a界🙂z")
		})
	}
}

func newBuffer(t *testing.T, text string) *core.Buffer {
	t.Helper()
	buf, err := core.NewBuffer(text)
	if err != nil {
		t.Fatal(err)
	}
	return buf
}

func assertBufferText(t *testing.T, buf *core.Buffer, want string) {
	t.Helper()
	lines, err := buf.ReadLines(0, buf.LineCount())
	if err != nil {
		t.Fatal(err)
	}
	if wantLines := strings.Split(want, "\n"); !slices.Equal(lines, wantLines) {
		t.Fatalf("buffer lines = %q; want %q", lines, wantLines)
	}
}
